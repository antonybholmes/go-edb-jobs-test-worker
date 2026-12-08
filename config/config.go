package config

import (
	"context"
	"crypto"
	"os"

	"github.com/antonybholmes/go-sys"
	"github.com/antonybholmes/go-sys/log"
	awsauth "github.com/antonybholmes/go-web/auth/aws"
	"github.com/antonybholmes/go-web/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"go.yaml.in/yaml/v4"
)

type AppConfig struct {
	AWS struct {
		S3 struct {
			Bucket aws.S3Bucket `yaml:"-"`
		} `yaml:"-"`
		CloudFront struct {
			Jobs struct {
				Domain        string        `yaml:"domain"`
				PrivateRSAKey crypto.Signer `yaml:"-"`
				KeyPairID     string        `yaml:"-"`
			}
		} `yaml:"cloudfront"`
		SQS struct {
			URLs struct {
				Mail string `yaml:"-"`
				Dev  struct {
					Jobs struct {
						Worker string `yaml:"worker"`
					} `yaml:"jobs"`
				} `yaml:"dev"`
				Prod struct {
					Jobs struct {
						Worker string `yaml:"worker"`
					} `yaml:"jobs"`
				} `yaml:"prod"`
			} `yaml:"urls"`
			Threads         int `yaml:"threads"`
			WaitTimeSecs    int `yaml:"waitTimeSecs"`
			MaxReceiveCount int `yaml:"maxReceiveCount"`
		} `yaml:"sqs"`
	} `yaml:"aws"`

	Files struct {
		TmpDir string `yaml:"tmp"`
	} `yaml:"files"`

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

func Load(ctx context.Context, ssmClient *ssm.Client) *AppConfig {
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

	ssmDbStore := aws.NewSSMStore(ssmClient, "/edb-db-server")

	ssmDbSettingsStore := aws.NewSSMSettingsStore(ssmDbStore)

	cfg.App.DatabaseURL = ssmDbSettingsStore.GetSecureAutoSetting(ctx, "/databases/edb/url")

	ssmJobsStore := aws.NewSSMStore(ssmClient, "/edb-jobs-service")

	ssmSettingsStore := aws.NewSSMSettingsStore(ssmJobsStore)

	ssmSettingsStore.GetJsonSetting(ctx, "/s3/jobs/bucket", aws.ParameterModeNone, &cfg.AWS.S3.Bucket)

	cfg.AWS.CloudFront.Jobs.KeyPairID = ssmSettingsStore.GetSecureSetting(ctx, "/cloudfront/jobs/key-pair-id") // env.EnvOrMust("AWS_CLOUDFRONT_JOBS_KEY_PAIR_ID", cfg.AWS.CloudFront.Jobs.KeyPairID)

	ssmMailStore := aws.NewSSMStore(ssmClient, "/edb-mail-service")
	ssmMailSettingsStore := aws.NewSSMSettingsStore(ssmMailStore)

	cfg.AWS.SQS.URLs.Mail = ssmMailSettingsStore.GetSecureAutoSetting(ctx, "/aws/sqs/urls/mail")

	//
	// Load EC keys
	//

	ssmKeyStore := awsauth.NewSSMKeyStore(ssmJobsStore)
	cfg.AWS.CloudFront.Jobs.PrivateRSAKey = ssmKeyStore.GetPrivatePEM(ctx, "/cloudfront/jobs/jobs.rsa.private.pem")

	return &cfg
}
