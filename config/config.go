package config

import (
	"crypto"
	"os"
	"sync"

	"github.com/antonybholmes/go-sys"
	"github.com/antonybholmes/go-sys/auth"
	"github.com/antonybholmes/go-sys/env"
	"github.com/antonybholmes/go-sys/log"

	"go.yaml.in/yaml/v4"
)

type AppConfig struct {
	AWS struct {
		S3 struct {
			Buckets struct {
				Jobs string `yaml:"-"`
			} `yaml:"-"`
			Folder string `yaml:"folder"`
		} `yaml:"s3"`
		CloudFront struct {
			Jobs struct {
				PrivateRSAKey crypto.Signer `yaml:"-"`
				KeyPairID     string        `yaml:"-"`
			}
		} `yaml:"-"`
		SQS struct {
			QueueURLs struct {
				Email string `yaml:"-"`
				Jobs  struct {
					Worker string `yaml:"-"`
				} `yaml:"-"`
			} `yaml:"-"`
			Threads         int `yaml:"threads"`
			WaitTimeSecs    int `yaml:"waitTimeSecs"`
			MaxReceiveCount int `yaml:"maxReceiveCount"`
		} `yaml:"sqs"`
	} `yaml:"aws"`

	Files struct {
		TmpDir string `yaml:"tmp"`
	} `yaml:"files"`
	Jobs struct {
		Domain string `yaml:"domain"`
	} `yaml:"jobs"`
	App struct {
		URL         string `yaml:"url"`
		Domain      string `yaml:"domain"`
		LogFile     string `yaml:"logFile"`
		Port        string `yaml:"port"`
		DatabaseURL string `yaml:"-"`
		Email       struct {
			From string `yaml:"from"`
		} `yaml:"email"`
		Version         sys.VersionInfo `yaml:"-"`
		TrustedProxies  []string        `yaml:"trustedProxies"`
		MaxBodyBytes    int64           `yaml:"maxBodyBytes"`
		PollIntervalSec int             `yaml:"pollIntervalSeconds"`
	} `yaml:"app"`
	Cors struct {
		AllowOrigins     []string `yaml:"allowOrigins"`
		AllowMethods     []string `yaml:"allowMethods"`
		AllowHeaders     []string `yaml:"allowHeaders"`
		AllowCredentials bool     `yaml:"allowCredentials"`
		MaxAge           int      `yaml:"maxAge"`
	} `yaml:"cors"`
	Outbox struct {
		Duration int `yaml:"duration"`
	} `yaml:"outbox"`
}

const (
	Name       = "Experiments Job Server"
	AppName    = "edb-job-server"
	Copyright  = "Copyright (C) 2026 Antony Holmes"
	ConfigFile = "config.yaml"
)

var (
	cfg  *AppConfig
	once sync.Once
)

func LoadConfig() *AppConfig {
	data, err := os.ReadFile(ConfigFile)

	if err != nil {
		log.Fatal().Msgf("failed to parse config file: %v", err)
		os.Exit(1)
	}

	var cfg AppConfig

	if err := yaml.Load(data, &cfg); err != nil {
		log.Fatal().Msgf("failed to parse config file: %v", err)
		os.Exit(1)
	}

	cfg.App.Version = sys.Must(sys.LoadVersionInfo("version.json"))

	cfg.App.DatabaseURL = env.EnvOrMust("DATABASE_URL", cfg.App.DatabaseURL)
	cfg.AWS.S3.Buckets.Jobs = env.EnvOrMust("AWS_S3_JOBS_BUCKET", cfg.AWS.S3.Buckets.Jobs)
	cfg.AWS.SQS.QueueURLs.Jobs.Worker = env.EnvOrMust("AWS_SQS_JOBS_TEST_WORKER_URL", cfg.AWS.SQS.QueueURLs.Jobs.Worker)
	cfg.AWS.SQS.QueueURLs.Email = env.EnvOrMust("AWS_SQS_EMAIL_URL", cfg.AWS.SQS.QueueURLs.Email)

	cfg.AWS.CloudFront.Jobs.KeyPairID = env.EnvOrMust("AWS_CLOUDFRONT_JOBS_KEY_PAIR_ID", cfg.AWS.CloudFront.Jobs.KeyPairID)

	//
	// Load EC keys
	//

	cfg.AWS.CloudFront.Jobs.PrivateRSAKey, err = auth.LoadPrivatePEM("cloudfront.rsa.private.pem")
	if err != nil {
		log.Fatal().Msgf("%s", err)
	}

	return &cfg
}

func Instance() *AppConfig {
	once.Do(func() {
		cfg = LoadConfig()
	})

	return cfg
}
