package cloud

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kerberos-io/agent/machinery/src/log"
	"github.com/kerberos-io/agent/machinery/src/models"
	"github.com/minio/minio-go/v6"
)

func UploadS3(configuration *models.Configuration, fullname string) (bool, bool, error) {

	config := configuration.Config
	fileName := filepath.Base(fullname)

	// timestamp_microseconds_instanceName_regionCoordinates_numberOfChanges_token
	// 1564859471_6-474162_oprit_577-283-727-375_1153_27.mp4
	// - Timestamp
	// - Size + - + microseconds
	// - device
	// - Region
	// - Number of changes
	// - Token

	if config.S3 == nil {
		errorMessage := "UploadS3: Uploading Failed, as no settings found"
		log.Log.Error(errorMessage)
		return false, false, errors.New(errorMessage)
	}

	// Legacy support, should get rid of it!
	aws_access_key_id := config.S3.Publickey
	aws_secret_access_key := config.S3.Secretkey

	// This is the new way ;)
	if config.HubKey != "" {
		aws_access_key_id = config.HubKey
	}
	if config.HubPrivateKey != "" {
		aws_secret_access_key = config.HubPrivateKey
	}

	// Check if we have some credentials otherwise we abort the request.
	if aws_access_key_id == "" || aws_secret_access_key == "" {
		errorMessage := "UploadS3: Uploading Failed, as no credentials found"
		log.Log.Error(errorMessage)
		return false, false, errors.New(errorMessage)
	}

	s3Client, err := minio.New(config.S3.URI, aws_access_key_id, aws_secret_access_key, false)
	if err != nil {
		errorMessage := "UploadS3: " + err.Error()
		log.Log.Error(errorMessage)
		return false, true, errors.New(errorMessage)
	}

	// Check if we need to use the proxy.
	if config.S3.ProxyURI != "" {
		var transport http.RoundTripper = &http.Transport{
			Proxy: func(*http.Request) (*url.URL, error) {
				return url.Parse(config.S3.ProxyURI)
			},
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		}
		s3Client.SetCustomTransport(transport)
	}

	fileParts := strings.Split(fileName, "_")

	deviceKey := config.Key
	startRecording, _ := strconv.ParseInt(fileParts[0], 10, 64)
	// devicename := fileParts[2]
	// coordinates := fileParts[3]
	//numberOfChanges := fileParts[4]
	// token, _ := strconv.Atoi(fileParts[5])

	log.Log.Info("UploadS3: Upload started for " + fullname)

	file, err := os.OpenFile(fullname, os.O_RDWR, 0755)
	if file != nil {
		defer file.Close()
	}

	if err != nil {
		errorMessage := "UploadS3: " + err.Error()
		log.Log.Error(errorMessage)
		return false, true, errors.New(errorMessage)
	}

	fileInfo, err := file.Stat()
	if err != nil {
		errorMessage := "UploadS3: " + err.Error()
		log.Log.Error(errorMessage)
		return false, true, errors.New(errorMessage)
	}

	// Convert epoch time to time.Time
	// Support both seconds and milliseconds format
	// If timestamp > 1e10, it's in milliseconds (13 digits)
	// Otherwise, it's in seconds (10 digits)
	var recordTime time.Time
	if startRecording > 1e10 {
		// Milliseconds format
		recordTime = time.Unix(startRecording/1000, 0)
	} else {
		// Seconds format
		recordTime = time.Unix(startRecording, 0)
	}
	// Format the date as YYYY/MM/DD
	dateFolder := fmt.Sprintf("%d/%02d/%02d", recordTime.Year(), recordTime.Month(), recordTime.Day())

	n, err := s3Client.PutObject(config.S3.Bucket,
		config.AIBox.AgentId+"/"+dateFolder+"/"+fileName,
		file,
		fileInfo.Size(),
		minio.PutObjectOptions{
			ContentType: "image/jpeg",
			// StorageClass: "STANDARD",
			UserMetadata: map[string]string{
				"event-timestamp":         strconv.FormatInt(startRecording, 10),
				"event-microseconds":      deviceKey,
				"event-instancename":      "aibox",
				"event-regioncoordinates": "vns",
				"event-numberofchanges":   deviceKey,
				// "event-token":             strconv.Itoa(token),
				"productid":  deviceKey,
				"publickey":  aws_access_key_id,
				"uploadtime": "now",
			},
		})

	if err != nil {
		errorMessage := "UploadS3: Uploading Failed, " + err.Error()
		log.Log.Error(errorMessage)
		return false, true, errors.New(errorMessage)
	} else {
		log.Log.Info("UploadS3: Upload Finished, file has been uploaded to bucket: " + strconv.FormatInt(n, 10))
		return true, true, nil
	}
}
