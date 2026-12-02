package billing

import (
	"strings"
	"testing"
)

func TestPrivateStorageFailsClosedInProductionAndStaging(t *testing.T) {
	t.Setenv("MINIO_ENDPOINT", "")
	t.Setenv("MINIO_ACCESS_KEY", "")
	t.Setenv("MINIO_SECRET_KEY", "")
	t.Setenv("BILLING_MINIO_BUCKET", "")
	t.Setenv("BILLING_ALLOW_LOCAL_STORAGE_FOR_TEST", "1")

	for _, env := range []string{"production", "staging"} {
		t.Setenv("APP_ENV", env)
		if _, err := storePrivatePDF("test-doc", []byte("%PDF-1.4\n")); err == nil || !strings.Contains(err.Error(), "MINIO_REQUIRED") {
			t.Fatalf("expected MINIO_REQUIRED in %s even with override, got %v", env, err)
		}
		if _, err := readPrivatePDF("test-doc"); err == nil || !strings.Contains(err.Error(), "MINIO_REQUIRED") {
			t.Fatalf("expected MINIO_REQUIRED on read in %s even with override, got %v", env, err)
		}
	}
}
