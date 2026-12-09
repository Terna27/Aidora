package evidencestore

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestS3StoreUsesOnlyPrivateBucketAndOpaqueObjectPath(t *testing.T) {
	const key = "responder-evidence/synthetic-object"
	const payload = "%PDF-1.4 synthetic fixture"
	var methods []string
	var mutex sync.Mutex
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		methods = append(methods, r.Method)
		mutex.Unlock()
		if r.URL.Path != "/synthetic-private-bucket/"+key ||
			!strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") ||
			r.Header.Get("X-Amz-Acl") != "" {
			t.Error("unexpected object path, signature or ACL")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodPut:
			content, err := io.ReadAll(r.Body)
			if err != nil || string(content) != payload || r.Header.Get("Content-Type") != "application/pdf" {
				t.Error("unexpected stored content")
			}
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			_, _ = io.WriteString(w, payload)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	client := s3.NewFromConfig(aws.Config{
		Region: "us-east-1", HTTPClient: server.Client(),
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "synthetic-test-access", SecretAccessKey: "synthetic-test-secret"}, nil
		}),
	}, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(server.URL)
		options.UsePathStyle = true
	})
	store := &Store{client: client, bucket: "synthetic-private-bucket"}
	ctx := context.Background()
	if err := store.Put(ctx, key, "application/pdf", strings.NewReader(payload), int64(len(payload))); err != nil {
		t.Fatal(err)
	}
	object, err := store.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	result, err := io.ReadAll(object)
	_ = object.Close()
	if err != nil || string(result) != payload {
		t.Fatal("unexpected retrieved content")
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	mutex.Lock()
	defer mutex.Unlock()
	if strings.Join(methods, ",") != "PUT,GET,DELETE" {
		t.Fatalf("unexpected S3 method sequence: %v", methods)
	}
}
