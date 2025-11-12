package main

import (
	"fmt"
	"log"
	"net/http"
	"notes/models"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

func authMiddlerWare(c *gin.Context) {
	key := os.Getenv("JWT_SECRET")
	if key == "" {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error": "jwt secret is missing",
		})
		return
	}
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"error": "Authorization header is missing",
		})
		return
	}
	parts := strings.Split(authHeader, " ")
	fmt.Println(len(parts))
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"error": "Authorization header format must be Bearer {token}",
		})
		return
	}
	tokenstring := parts[1]
	// parse the token
	token, err := jwt.Parse(tokenstring, func(t *jwt.Token) (any, error) {
		// first we will ensure singing method was sh256
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok || t.Method.Alg() != "HS256" {
			return nil, jwt.ErrSignatureInvalid

		}

		return []byte(key), nil
	})
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"error": "invalid token",
			"msg":   err.Error(),
		})
		return
	}
	// exract claims and check expiration
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"error": "Invalid claims",
		})
		return
	}

	if exp, ok := claims["exp"].(float64); ok {
		if int64(exp) < time.Now().Unix() {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "token expired",
			})
			return
		}
	}
	// check if user exists in database
	email, ok := claims["email"].(string)
	if !ok || email == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"error": "email is not present in the token",
		})
		return

	}

	var user models.User
	err = dbCon.Where("email = ?", email).First(&user).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "email not found",
			})
			return
		}
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error": "database error" + err.Error(),
		})
		return

	}
	c.Set("user", user) // store claims and context

	c.Next()
}

func CreateNotes(c *gin.Context) {
	val, ok := c.Get("user")
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "context not updated",
		})
		return
	}
	user := val.(models.User)

	var userNotes models.UserNotes
	err := c.ShouldBindJSON(&userNotes)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}
	if len(userNotes.Title) > 150 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "your title lenght must be 150",
		})
		return
	}
	notes := models.Note{
		UserID:  user.ID,
		Title:   userNotes.Title,
		Content: userNotes.Content,
	}
	err = dbCon.Create(&notes).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to create notes," + err.Error(),
		})
		return
	}
	// invalidate existing cache - if any
	pattern := "notes:user:" + strconv.Itoa(int(user.ID)) + "*"

	err = DeleteKeysByPatternClassic(c, pattern)
	if err != nil {
		log.Println("could not delete exiting cache, err:", err)
	}

	c.JSON(200, gin.H{
		"msg": "note created succefully ",
	})

}

func DeleteNotes(c *gin.Context) {
	u, ok := c.Get("user")
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "context not updated",
		})
		return
	}

	user := u.(models.User)
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "NotesId is requried",
		})
		return
	}
	// find the notes and ensure belongs to same user
	var note models.Note
	err := dbCon.Where("id = ? AND user_id = ?", id, user.ID).First(&note).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "no notes found with this id",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "error in finding note",
		})
		return
	}
	// now we delete the note
	err = dbCon.Delete(&note).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to delete note",
		})
		return
	}
	// invalidate existing cache - if any
	pattern := "notes:user:" + strconv.Itoa(int(user.ID)) + "*"

	err = DeleteKeysByPatternClassic(c, pattern)
	if err != nil {
		log.Println("could not delete exiting cache, err:", err)
	}

	c.JSON(200, gin.H{
		"msg": "note deleted successfully",
	})

}
func UpdatedNotes(c *gin.Context) {
	val, ok := c.Get("user")
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "context not updated",
		})
		return
	}

	user := val.(models.User)
	var updatedData models.UpdateNoteReq
	err := c.ShouldBindJSON(&updatedData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to unmarshal request body, " + err.Error(),
		})
		return
	}
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "NotesId is requried",
		})
		return
	}
	var noteId models.Note
	err = dbCon.Where("id = ? AND user_id = ?", id, user.ID).First(&noteId).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "no notes found with this id",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "error in finding note",
		})
		return
	}
	if noteId.Title == updatedData.Title || noteId.Content == updatedData.Content {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "content should be new, for partial update try PATCH method",
		})
		return

	}
	noteId.Title = updatedData.Title
	noteId.Content = updatedData.Content

	err = dbCon.Save(&noteId).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to update data",
		})
		return

	}
	// invalidate existing cache - if any
	pattern := "notes:user:" + strconv.Itoa(int(user.ID)) + "*"
	err = DeleteKeysByPatternClassic(c, pattern)
	if err != nil {
		log.Println("could not delete exiting cache, err:", err)
	}

	c.JSON(200, gin.H{
		"msg": "note updated sucessfully",
	})

}

func partialUpdate(c *gin.Context) {
	u, ok := c.Get("user")
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "context not updated",
		})
		return
	}
	user := u.(models.User)
	var updatedData models.UpdatePartialNoteReq
	err := c.ShouldBindJSON(&updatedData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to unmarshal request body, " + err.Error(),
		})
		return
	}
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "NotesId is requried",
		})
		return
	}
	var noteId models.Note
	err = dbCon.Where("id = ? AND user_id = ?", id, user.ID).First(&noteId).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "no notes found with this id",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "error in finding note",
		})
		return
	}
	// update only the fields that are requried
	if updatedData.Title != nil {
		if len(*updatedData.Title) > 150 {
			c.JSON(http.StatusBadRequest, gin.H{
				"erro": "the lenght should be under 150 char",
			})
			return

		}
		noteId.Title = *updatedData.Title
	}
	if updatedData.Content != nil {
		noteId.Content = *updatedData.Content
	}
	err = dbCon.Save(&noteId).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to update data",
		})
		return

	}

	// invalidate existing cache - if any
	pattern := "notes:user:" + strconv.Itoa(int(user.ID)) + "*"
	err = DeleteKeysByPatternClassic(c, pattern)
	if err != nil {
		log.Println("could not delete exiting cache, err:", err)
	}

	c.JSON(200, gin.H{
		"msg": "note updated sucessfully",
	})

}

func readNotes(c *gin.Context) {
	u, ok := c.Get("user")
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "context not updated",
		})
		return
	}
	user := u.(models.User)
	pageStr := c.Query("page")
	limitStr := c.Query("limit")

	// defults
	page, limit := 1, 10

	if pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			page = p

		}
		if page <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "page should be greater than zero",
			})
			return

		}
	}
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l

		}
		if limit <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "limit should be greater than zero",
			})
			return

		}
	}
	// check redis if notes exists
	// 1. create cache key
	key := makeCacheKey(strconv.Itoa(int(user.ID)), pageStr, limitStr)
	offset := (page - 1) * limit
	var notes []models.Note
	err := getFromRedis(c, rdb, key, &notes)
	if err != nil && err != redis.Nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": " get error from redis" + err.Error(),
		})
		return

	}
	if err == redis.Nil {

		qurey := dbCon.Where("user_id = ?", user.ID).Order("created_at DESC")
		// if no query params, only fetch latest ten
		if pageStr == "" && limitStr == "" {
			qurey = qurey.Limit(10)
		} else {
			qurey = qurey.Limit(limit).Offset(offset)
		}
		err = qurey.Find(&notes).Error
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed to fetch notes from database",
			})
			return
		}
		// set to redis this data as cache
		err = setToRedis(c, key, notes, time.Hour)
		if err != nil {
			fmt.Println("failed to add data in redis", err)
		}
	}
	c.JSON(200, gin.H{
		"page":  page,
		"limit": limit,
		"count": len(notes),
		"notes": notes,
	})

}
