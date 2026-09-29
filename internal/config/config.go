package config

import (
	"fmt"
	"os"
	"strings"
)

func Validate() error {
	required := []string{
		"DATABASE_URL",
		"JWT_SECRET",
		"ADMIN_API_KEY",
	}

	for _, name := range required {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			return fmt.Errorf("%s environment variable is required", name)
		}
	}

	provider := strings.ToLower(strings.TrimSpace(os.Getenv("VERIFICATION_STORAGE_PROVIDER")))
	if provider == "supabase" {
		storageRequired := []string{
			"SUPABASE_STORAGE_BUCKET",
			"SUPABASE_S3_ENDPOINT",
			"SUPABASE_S3_REGION",
			"SUPABASE_S3_ACCESS_KEY_ID",
			"SUPABASE_S3_SECRET_ACCESS_KEY",
		}
		for _, name := range storageRequired {
			if strings.TrimSpace(os.Getenv(name)) == "" {
				return fmt.Errorf("%s environment variable is required when VERIFICATION_STORAGE_PROVIDER=supabase", name)
			}
		}
	}

	return nil
}
