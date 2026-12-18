package main

import (
	"context"

	"github.com/antonybholmes/go-edb-jobs-test-worker/config"
	"github.com/antonybholmes/go-edb-jobs-test-worker/worker"

	dbjobs "github.com/antonybholmes/go-jobs/db"
	"github.com/antonybholmes/go-jobs/handlers"
	awsmail "github.com/antonybholmes/go-mail/aws"
	userdb "github.com/antonybholmes/go-users/db"
	awsdb "github.com/antonybholmes/go-users/db/aws"
	userfiles "github.com/antonybholmes/go-users/files"
	webforms "github.com/antonybholmes/go-web/forms"

	"sync"

	awsjobs "github.com/antonybholmes/go-jobs/aws"
	"github.com/antonybholmes/go-sys/env"
	"github.com/antonybholmes/go-sys/log"
	awsweb "github.com/antonybholmes/go-web/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	// Importing this package sets GOMEMLIMIT automatically from the cgroup memory limit.
	// By default, it sets GOMEMLIMIT to 90% of the cgroup memory limit.
	// Set the AUTOMEMLIMIT environment variable to a ratio in (0.0, 1.0], or "off".
	_ "github.com/KimMachineGun/automemlimit"
)

func main() {
	env.Load()
	log.SetAppName(config.AppName)
	ctx := context.Background()

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatal().Msgf("load AWS configuration: %v", err)
	}

	ssmClient := ssm.NewFromConfig(awsCfg)

	appconfig := config.Load(ctx, ssmClient)

	sqsClient := sqs.NewFromConfig(awsCfg)

	pgxConfig, err := pgxpool.ParseConfig(appconfig.App.DatabaseURL)
	if err != nil {
		log.Fatal().Msgf("configure PostgreSQL: %v", err)
	}

	// enable caching for prepared statements
	pgxConfig.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheStatement
	pgxConfig.ConnConfig.StatementCacheCapacity = 128

	pool, err := pgxpool.NewWithConfig(ctx, pgxConfig)
	if err != nil {
		log.Fatal().Msgf("configure PostgreSQL: %v", err)
	}

	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatal().Msgf("connect to PostgreSQL: %v", err)
	}

	// Create the email queue sending emails in addition to handling job submissions
	emailQueue := awsmail.NewSQSMailQueue(sqsClient,
		webforms.MustParseEmailAddress(appconfig.App.Email.From),
		appconfig.AWS.SQS.URLs.Mail)

	s3Client := s3.NewFromConfig(awsCfg)

	// Create the S3 store for job file uploads.
	s3Store := awsweb.NewS3Store(s3Client, &appconfig.AWS.S3.Bucket)

	// For storing job specific data
	s3ObjectStore := userfiles.NewUserFileS3ObjectStore(s3Store, "jobs")
	s3JobStore := awsjobs.NewS3JobStore(s3ObjectStore)

	// For notifying the job processing queue of new submissions.

	userFileDBStore := userdb.NewUserFileDBStore(pool)
	userS3DBStore := awsdb.NewUserS3DBStore(userFileDBStore, &appconfig.AWS.S3.Bucket)
	dbStore := dbjobs.NewPostgresStore(userS3DBStore)

	cloudFrontStore := awsweb.NewCloudFrontStore(
		appconfig.AWS.CloudFront.Jobs.Domain,
		appconfig.AWS.CloudFront.Jobs.KeyPairID,
		appconfig.AWS.CloudFront.Jobs.PrivateRSAKey,
	)

	// Define all the consumers we need for each queue

	// handlers := map[jobs.JobType]local.JobFunc{
	// 	jobs.JobTypeCrispr: crispr.ProcessFile,
	// 	jobs.JobTypeTest:   test.ProcessFile,
	// }

	var wg sync.WaitGroup

	// Monitor submitted and completed job queues
	// wg.Go(func() {
	// 	submitJobConsumer := handlers.NewSubmittedJobConsumer(appconfig, sqsClient, emailQueue, pool)
	// 	submitJobConsumer.ConsumeJobs(ctx)
	// })

	// Monitor run job queue to run jobs
	wg.Go(func() {
		sqsStore := awsweb.NewSQSStore(sqsClient,
			env.ProdOrDev(appconfig.AWS.SQS.URLs.Prod.Jobs.Worker, appconfig.AWS.SQS.URLs.Dev.Jobs.Worker))

		sqsConsumer, err := awsweb.NewSQSConsumer(sqsStore,
			appconfig.AWS.SQS.Threads,
			appconfig.AWS.SQS.WaitTimeSecs,
			appconfig.AWS.SQS.MaxReceiveCount,
		)

		if err != nil {
			log.Fatal().Msgf("configure SQS consumer: %v", err)
		}

		processor := handlers.NewLocalFileJobProcessor(s3ObjectStore,
			s3JobStore,
			dbStore,
			cloudFrontStore,
			emailQueue,
			"jobs",
			appconfig.Files.TmpDir,
		)

		runJobConsumer := handlers.NewRunJobConsumer(sqsConsumer,
			processor)

		runJobConsumer.ConsumeJobs(ctx, worker.ProcessFile)
	})

	wg.Wait()
}
