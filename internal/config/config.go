package config

import (
	"fmt"
	"os"
)

func Validate() error {
	required := []string{
		"DATABASE_URL",
		"JWT_SECRET",
		"ADMIN_API_KEY",
		"PAYSTACK_SECRET_KEY",
	}

	for _, name := range required {
		if os.Getenv(name) == "" {
			return fmt.Errorf("%s environment variable is required", name)
		}
	}

	return nil
}
