package main

import (
	"fmt"

	"github.com/joho/godotenv"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/viper"
)

func main() {
	// Test direct .env.local reading
	fmt.Println("=== Direct .env.local reading ===")
	vars, err := godotenv.Read(".env.local")
	if err != nil {
		fmt.Printf("Error reading .env.local: %v\n", err)
	} else {
		fmt.Printf("REDIS_PORT from .env.local: %s\n", vars["REDIS_PORT"])
		fmt.Printf("WEB_RESEARCH_ENABLED from .env.local: %s\n", vars["WEB_RESEARCH_ENABLED"])
	}

	// Test config.LoadAll()
	fmt.Println("\n=== After config.LoadAll() ===")
	err = config.LoadAll()
	if err != nil {
		fmt.Printf("Error in config.LoadAll(): %v\n", err)
		return
	}

	fmt.Printf("config.RedisAddr(): %s\n", config.RedisAddr())
	fmt.Printf("config.RedisPort(): %d\n", config.RedisPort())
	fmt.Printf("config.WebResearchEnabled(): %t\n", config.WebResearchEnabled())

	// Check environment variables
	fmt.Println("\n=== Environment variables ===")
	fmt.Printf("REDIS_PORT env var: %s\n", config.GetEnvDirect("REDIS_PORT"))
	fmt.Printf("WEB_RESEARCH_ENABLED env var: %s\n", config.GetEnvDirect("WEB_RESEARCH_ENABLED"))

	// Check Viper values directly
	fmt.Println("\n=== Viper values ===")
	fmt.Printf("viper.GetString(\"REDIS_HOST\"): %s\n", viper.GetString("REDIS_HOST"))
	fmt.Printf("viper.GetString(\"REDIS_PORT\"): %s\n", viper.GetString("REDIS_PORT"))
	fmt.Printf("viper.GetInt(\"REDIS_PORT\"): %d\n", viper.GetInt("REDIS_PORT"))
	fmt.Printf("viper.GetString(\"WEB_RESEARCH_ENABLED\"): %s\n", viper.GetString("WEB_RESEARCH_ENABLED"))
	fmt.Printf("viper.GetBool(\"WEB_RESEARCH_ENABLED\"): %t\n", viper.GetBool("WEB_RESEARCH_ENABLED"))

	// Check RedisURL
	fmt.Println("\n=== RedisURL check ===")
	redisURL := viper.GetString("REDIS_URL")
	fmt.Printf("REDIS_URL: %s\n", redisURL)
	if redisURL != "" {
		fmt.Printf("Would parse REDIS_URL and return addr from it\n")
	} else {
		fmt.Printf("REDIS_URL is empty, will use host:port format\n")
	}
}
