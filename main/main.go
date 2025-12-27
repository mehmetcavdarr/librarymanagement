package main

import (
	"context"
	"log"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

var (
	client         *mongo.Client
	userCollection *mongo.Collection
	bookCollection *mongo.Collection
)

// User model
type User struct {
	ID            primitive.ObjectID   `bson:"_id,omitempty" json:"id"`
	Username      string               `bson:"username" json:"username"`
	Password      string               `bson:"password" json:"-"` // Şifre JSON’da gösterilmez
	BorrowedBooks []primitive.ObjectID `bson:"borrowedBooks" json:"borrowedBooks"`
}

// Book model
type Book struct {
	ID         primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	Title      string              `bson:"title" json:"title"`
	Author     string              `bson:"author" json:"author"`
	BorrowedBy *primitive.ObjectID `bson:"borrowedBy,omitempty" json:"borrowedBy,omitempty"`
}

// Şifre hash’leme
func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	return string(bytes), err
}

// Şifre kontrolü
func checkPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// MongoDB’ye bağlanma
func connectDB() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var err error
	// MongoDB bağlantı URI’si;28017
	client, err = mongo.Connect(ctx, options.Client().ApplyURI("mongodb://localhost:28017"))
	if err != nil {
		log.Fatal("MongoDB bağlantısı başarısız:", err)
	}

	db := client.Database("library")
	userCollection = db.Collection("users")
	bookCollection = db.Collection("books")
}

func main() {
	connectDB()

	app := fiber.New()
	app.Use(logger.New())

	// Kullanıcı işlemleri
	app.Post("/register", register)
	app.Post("/login", login)
	app.Get("/user/:id", getUser)
	app.Delete("/user/:id", deleteUser)

	// Kitap işlemleri
	app.Post("/borrow/:bookId", borrowBook)
	app.Post("/return/:bookId", returnBook)

	// Yeni eklenen kitap işlemleri
	app.Post("/book", addBook)   // Yeni kitap ekleme
	app.Get("/books", listBooks) // Eklenen kitapları listeleme

	log.Fatal(app.Listen(":3000"))
}

// Kayıt olma endpoint’i
func register(c *fiber.Ctx) error {
	log.Println("DEBUG: register endpoint’e girildi")
	type Request struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	var body Request
	if err := c.BodyParser(&body); err != nil {
		log.Println("DEBUG: Body parse hatası", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz istek verisi"})
	}
	hashedPassword, err := hashPassword(body.Password)
	if err != nil {
		log.Println("DEBUG: Şifre hashleme hatası", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Şifre hashlenemedi"})
	}
	user := User{
		Username:      body.Username,
		Password:      hashedPassword,
		BorrowedBooks: []primitive.ObjectID{},
	}
	res, err := userCollection.InsertOne(context.Background(), user)
	if err != nil {
		log.Println("DEBUG: Kullanıcı ekleme hatası", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Kullanıcı oluşturulamadı"})
	}
	user.ID = res.InsertedID.(primitive.ObjectID)
	log.Println("DEBUG: Kullanıcı başarıyla oluşturuldu:", user.ID)
	return c.Status(fiber.StatusCreated).JSON(user)
}

// Giriş yapma endpoint’i
func login(c *fiber.Ctx) error {
	log.Println("DEBUG: login endpoint’e girildi")
	type Request struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	var body Request
	if err := c.BodyParser(&body); err != nil {
		log.Println("DEBUG: Body parse hatası", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz istek"})
	}
	var user User
	err := userCollection.FindOne(context.Background(), bson.M{"username": body.Username}).Decode(&user)
	if err != nil {
		log.Println("DEBUG: Kullanıcı bulunamadı", err)
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Kullanıcı bulunamadı"})
	}
	if !checkPasswordHash(body.Password, user.Password) { //user password veritaabnindan gelen sifre
		log.Println("DEBUG: Şifre uyuşmazlığı")
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Hatalı şifre"})
	}
	log.Println("DEBUG: Giriş başarılı:", user.ID)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "Giriş başarılı", "user": user})
}

// Kullanıcı bilgilerini getirme endpoint’i
func getUser(c *fiber.Ctx) error {
	log.Println("DEBUG: getUser endpoint’e girildi")
	id := c.Params("id")
	objID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		log.Println("DEBUG: Geçersiz kullanıcı ID", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz kullanıcı ID"})
	}
	var user User
	err = userCollection.FindOne(context.Background(), bson.M{"_id": objID}).Decode(&user)
	if err != nil {
		log.Println("DEBUG: Kullanıcı bulunamadı", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Kullanıcı bulunamadı"})
	}
	log.Println("DEBUG: Kullanıcı bilgisi getirildi:", user.ID)
	return c.Status(fiber.StatusOK).JSON(user)
}

// Kullanıcı silme endpoint’i
func deleteUser(c *fiber.Ctx) error {
	log.Println("DEBUG: deleteUser endpoint’e girildi")
	id := c.Params("id")
	objID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		log.Println("DEBUG: Geçersiz kullanıcı ID", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz kullanıcı ID"})
	}
	res, err := userCollection.DeleteOne(context.Background(), bson.M{"_id": objID})
	if err != nil || res.DeletedCount == 0 {
		log.Println("DEBUG: Kullanıcı silinemedi", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Kullanıcı silinemedi"})
	}
	log.Println("DEBUG: Kullanıcı silindi:", objID)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "Kullanıcı başarıyla silindi"})
}

// Kitap ödünç alma endpoint’i
func borrowBook(c *fiber.Ctx) error {
	log.Println("DEBUG: borrowBook endpoint’e girildi")
	bookId := c.Params("bookId")
	userId := c.Query("userId")
	if userId == "" {
		log.Println("DEBUG: Kullanıcı ID eksik")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Kullanıcı ID gereklidir"})
	}
	bookObjID, err := primitive.ObjectIDFromHex(bookId)
	if err != nil {
		log.Println("DEBUG: Geçersiz kitap ID", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz kitap ID"})
	}
	userObjID, err := primitive.ObjectIDFromHex(userId)
	if err != nil {
		log.Println("DEBUG: Geçersiz kullanıcı ID", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz kullanıcı ID"})
	}
	var book Book
	err = bookCollection.FindOne(context.Background(), bson.M{"_id": bookObjID}).Decode(&book)
	if err != nil {
		log.Println("DEBUG: Kitap bulunamadı", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Kitap bulunamadı"})
	}
	if book.BorrowedBy != nil {
		log.Println("DEBUG: Kitap zaten ödünç alınmış")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Kitap zaten ödünç alınmış"})
	}
	var user User
	err = userCollection.FindOne(context.Background(), bson.M{"_id": userObjID}).Decode(&user)
	if err != nil {
		log.Println("DEBUG: Kullanıcı bulunamadı", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Kullanıcı bulunamadı"})
	}
	if len(user.BorrowedBooks) >= 2 {
		log.Println("DEBUG: Kullanıcının ödünç limiti dolu")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Kullanıcının ödünç alabileceği kitap limiti doldu"})
	}
	_, err = bookCollection.UpdateOne(context.Background(), bson.M{"_id": bookObjID}, bson.M{"$set": bson.M{"borrowedBy": userObjID}})
	if err != nil {
		log.Println("DEBUG: Kitap ödünç güncelleme hatası", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Kitap ödünç alınırken hata oluştu"})
	}
	_, err = userCollection.UpdateOne(context.Background(), bson.M{"_id": userObjID}, bson.M{"$push": bson.M{"borrowedBooks": bookObjID}})
	if err != nil {
		log.Println("DEBUG: Kullanıcı kaydı güncellenemedi", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Kullanıcı kaydı güncellenemedi"})
	}
	log.Println("DEBUG: Kitap ödünç alındı:", bookObjID, "->", userObjID)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "Kitap başarıyla ödünç alındı"})
}

// Kitap iade endpoint’i
func returnBook(c *fiber.Ctx) error {
	log.Println("DEBUG: returnBook endpoint’e girildi")
	bookId := c.Params("bookId")
	userId := c.Query("userId")
	if userId == "" {
		log.Println("DEBUG: Kullanıcı ID eksik")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Kullanıcı ID gereklidir"})
	}
	bookObjID, err := primitive.ObjectIDFromHex(bookId)
	if err != nil {
		log.Println("DEBUG: Geçersiz kitap ID", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz kitap ID"})
	}
	userObjID, err := primitive.ObjectIDFromHex(userId)
	if err != nil {
		log.Println("DEBUG: Geçersiz kullanıcı ID", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz kullanıcı ID"})
	}
	var book Book
	err = bookCollection.FindOne(context.Background(), bson.M{"_id": bookObjID}).Decode(&book)
	if err != nil {
		log.Println("DEBUG: Kitap bulunamadı", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Kitap bulunamadı"})
	}
	if book.BorrowedBy == nil || *book.BorrowedBy != userObjID {
		log.Println("DEBUG: Kitap bu kullanıcı tarafından alınmamış")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Kitap bu kullanıcı tarafından alınmamış"})
	}
	_, err = bookCollection.UpdateOne(context.Background(), bson.M{"_id": bookObjID}, bson.M{"$unset": bson.M{"borrowedBy": ""}})
	if err != nil {
		log.Println("DEBUG: Kitap iade güncelleme hatası", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Kitap iade edilirken hata oluştu"})
	}
	_, err = userCollection.UpdateOne(context.Background(), bson.M{"_id": userObjID}, bson.M{"$pull": bson.M{"borrowedBooks": bookObjID}})
	if err != nil {
		log.Println("DEBUG: Kullanıcı kaydı güncellenemedi", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Kullanıcı kaydı güncellenemedi"})
	}
	log.Println("DEBUG: Kitap iade edildi:", bookObjID, "->", userObjID)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "Kitap başarıyla iade edildi"})
}

// Yeni kitap ekleme endpoint’i
func addBook(c *fiber.Ctx) error {
	log.Println("DEBUG: addBook endpoint’e girildi")
	type Request struct {
		Title  string `json:"title"`
		Author string `json:"author"`
	}
	var body Request
	if err := c.BodyParser(&body); err != nil {
		log.Println("DEBUG: Body parse hatası", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Geçersiz istek verisi"})
	}
	book := Book{
		Title:      body.Title,
		Author:     body.Author,
		BorrowedBy: nil,
	}
	res, err := bookCollection.InsertOne(context.Background(), book)
	if err != nil {
		log.Println("DEBUG: Kitap eklenirken hata", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Kitap eklenemedi"})
	}
	book.ID = res.InsertedID.(primitive.ObjectID)
	log.Println("DEBUG: Kitap başarıyla eklendi:", book.ID)
	return c.Status(fiber.StatusCreated).JSON(book)
}

// Kitapları listeleme endpoint’i
func listBooks(c *fiber.Ctx) error {
	log.Println("DEBUG: listBooks endpoint’e girildi")
	cursor, err := bookCollection.Find(context.Background(), bson.M{})
	if err != nil {
		log.Println("DEBUG: Kitaplar alınamadı", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Kitaplar alınamadı"})
	}
	defer cursor.Close(context.Background())
	var books []Book
	for cursor.Next(context.Background()) {
		var book Book
		if err := cursor.Decode(&book); err != nil {
			log.Println("DEBUG: Decode hatası", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Kitaplar decode edilemedi"})
		}
		books = append(books, book)
	}
	log.Println("DEBUG: Kitaplar başarıyla alındı")
	return c.Status(fiber.StatusOK).JSON(books)
}

/*Kullanıcı Kaydı (Register):
Metot: POST
URL: http://localhost:3000/register
//Kullanıcı Girişi (Login):
Metot: POST
URL: http://localhost:3000/login
Kullanıcı Bilgilerini Getirme (Get User):
Metot: GET
URL: http://localhost:3000/user/{id}
Kullanıcı Silme (Delete User):
Metot: DELETE
URL: http://localhost:3000/user/{id}
Kitap Ödünç Alma (Borrow Book):
Metot: POST
URL: http://localhost:3000/borrow/{bookId}?userId={userId}
Kitap İade (Return Book):
Metot: POST
URL: http://localhost:3000/return/{bookId}?userId={userId}
Yeni Kitap Ekleme (Add Book):
Metot: POST
URL: http://localhost:3000/book
Kitapları Listeleme (List Books):
Metot: GET
URL: http://localhost:3000/books*/
