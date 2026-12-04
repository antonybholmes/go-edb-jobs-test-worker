package main

import (
	"context"

	"github.com/antonybholmes/go-edb-jobs-service/config"
	"github.com/antonybholmes/go-jobs/local"

	"github.com/antonybholmes/go-edb-jobs-service/local/test"

	dbjobs "github.com/antonybholmes/go-jobs/db"
	"github.com/antonybholmes/go-jobs/handlers"

	awsmail "github.com/antonybholmes/go-mail/aws"

	"sync"

	awsjobs "github.com/antonybholmes/go-jobs/aws"
	"github.com/antonybholmes/go-sys/env"
	"github.com/antonybholmes/go-sys/log"
	awsweb "github.com/antonybholmes/go-web/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	env.Load()

	appconfig := config.Instance()

	log.SetAppName(config.AppName)

	ctx := context.Background()

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatal().Msgf("load AWS configuration: %v", err)
	}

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
	emailQueue := awsmail.NewSQSEmailQueue(sqsClient,
		appconfig.App.Email.From,
		appconfig.AWS.SQS.QueueURLs.Email)

	s3Client := s3.NewFromConfig(awsCfg)

	// Create the S3 store for job file uploads.
	s3Store := awsweb.NewS3Store(s3Client, appconfig.AWS.S3.Buckets.Jobs)

	// For storing job specific data
	s3JobStore := awsjobs.NewS3JobStore(s3Store)

	// For notifying the job processing queue of new submissions.

	runJobQueue := awsjobs.NewSQSJobQueue(sqsClient, appconfig.AWS.SQS.QueueURLs.Jobs.Run)

	dbStore := dbjobs.NewPostgresStore(pool)

	runDbStore := dbjobs.NewPostgresRunStore(dbStore, runJobQueue)

	cloudFrontStore := awsweb.NewCloudFrontStore(
		appconfig.Jobs.Domain,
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
		sqsConsumer, err := awsweb.NewSQSConsumer(sqsClient,
			appconfig.AWS.SQS.QueueURLs.Jobs.Run,
			appconfig.AWS.SQS.Threads,
			appconfig.AWS.SQS.WaitTimeSecs,
			appconfig.AWS.SQS.MaxReceiveCount,
		)

		if err != nil {
			log.Fatal().Msgf("configure SQS consumer: %v", err)
		}

		processor := local.NewLocalFileJobProcessor(s3Store,
			s3JobStore,
			runDbStore,
			cloudFrontStore,
			emailQueue,
			appconfig.Files.TmpDir,
		)

		runJobConsumer := handlers.NewRunJobConsumer(sqsConsumer,
			processor)

		runJobConsumer.ConsumeJobs(ctx, test.ProcessFile)
	})

	wg.Wait()
}
