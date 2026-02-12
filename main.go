package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gin-gonic/gin"
)

func main() {
	// 1. RÉCUPÉRATION DES ENTRÉES (Configuration)
	// On récupère les accès via les variables d'environnement pour la sécurité
	accessKey := os.Getenv("CEPH_ACCESS_KEY")
	secretKey := os.Getenv("CEPH_SECRET_KEY")
	rgwEndpoint := os.Getenv("CEPH_ENDPOINT") // ex: http://192.168.1.100:7480

	if accessKey == "" || secretKey == "" || rgwEndpoint == "" {
		log.Fatal("ERREUR: Les variables CEPH_ACCESS_KEY, CEPH_SECRET_KEY et CEPH_ENDPOINT doivent être définies.")
	}

	// 2. CONFIGURATION DU CLIENT S3 POUR CEPH
	customResolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...interface{}) (aws.Endpoint, error) {
		return aws.Endpoint{
			URL:           rgwEndpoint,
			SigningRegion: "us-east-1",
		}, nil
	})

	cfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		config.WithEndpointResolverWithOptions(customResolver),
	)
	if err != nil {
		log.Fatalf("Impossible de charger la config: %v", err)
	}

	client := s3.NewFromConfig(cfg)

	// 3. INITIALISATION DE L'API (GIN)
	r := gin.Default()

	// ROUTE 1: Audit du cluster (Lister les buckets)
	r.GET("/audit", func(c *gin.Context) {
		output, err := client.ListBuckets(context.TODO(), &s3.ListBucketsInput{})
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "DOWN",
				"error":  fmt.Sprintf("Erreur de connexion Ceph: %v", err),
			})
			return
		}

		var names []string
		for _, b := range output.Buckets {
			names = append(names, *b.Name)
		}

		c.JSON(http.StatusOK, gin.H{
			"status":  "UP",
			"cluster": "Ceph-Storage-Node-1",
			"buckets": names,
			"count":   len(names),
		})
	})

	// ROUTE 2: Création d'un nouveau bucket
	r.POST("/buckets/:name", func(c *gin.Context) {
		bucketName := c.Param("name")

		_, err := client.CreateBucket(context.TODO(), &s3.CreateBucketInput{
			Bucket: aws.String(bucketName),
		})

		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Impossible de créer le bucket"})
			return
		}

		c.JSON(http.StatusCreated, gin.H{
			"message": "Bucket créé avec succès",
			"bucket":  bucketName,
		})
	})

	// Lancement du serveur sur le port 8080
	fmt.Println("API de gestion Ceph lancée sur http://localhost:8080")
	r.Run(":8080")
}