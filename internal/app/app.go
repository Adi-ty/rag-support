package app

import (
	"context"
	"errors"
	"log"
	"os"

	"github.com/Adi-ty/rag-support/internal/config"
	"github.com/Adi-ty/rag-support/internal/vector"
	"github.com/pinecone-io/go-pinecone/v4/pinecone"
)

type Application struct {
	config        *config.Config
	Logger        *log.Logger
	PineconeIndex *pinecone.IndexConnection
}

var urls = []string{
	"https://wordpress.com/support/manage-purchases/cancel-a-purchase/",
	"https://wordpress.com/support/domains/update-contact-information/",
	"https://wordpress.com/support/wordpress-editor/blocks/payments/accept-payments/",
	"https://wordpress.com/support/connect-a-stripe-account/",
	"https://wordpress.com/support/domains/domain-expiration/",
	"https://wordpress.com/support/add-email/professional-email/",
	"https://wordpress.com/professional-email/",
	"https://wordpress.com/support/refunds/",
	"https://wordpress.com/support/domains/incoming-domain-transfer/",
	"https://wordpress.com/support/payment/#add-a-payment-method",
	"https://wordpress.com/support/account-recovery/",
	"https://wordpress.com/support/domains/connect-a-wix-domain/",
	"https://wordpress.com/support/domains/move-a-domain-to-another-wordpress-com-site/",
	"https://wordpress.com/support/domains/connect-existing-domain/#step-1-add-your-domain",
	"https://wordpress.com/support/domains/connect-existing-domain/",
	"https://wordpress.com/support/domains/domain-pricing-and-available-tlds/#supported-domain-extensions-tlds",
	"https://wordpress.com/support/transfer-a-site/",
	"https://wordpress.com/support/import/import-from-wix/",
	"https://wordpress.com/support/manage-purchases/downgrade-your-plan/",
	"https://wordpress.com/support/add-email/adding-google-workspace-to-your-site/",
	"https://wordpress.com/support/add-email/adding-google-workspace-to-your-site/cancel-move-google-workspace/",
	"https://wordpress.com/go/website-building/how-to-write-and-add-a-privacy-policy-to-your-wordpress-site/",
	"https://wordpress.com/support/wordpress-com-secure-sign-on-sso/",
	"https://wordpress.com/support/import/import-a-sites-content/",
	"https://wordpress.com/support/clear-your-sites-cache/",
	"https://wordpress.com/support/reset-your-site/",
	"https://wordpress.com/support/domains/connect-a-domain-alternative-method/",
}

func NewApplication() (*Application, error) {
	cfg := config.LoadConfig()
	if cfg == nil {
		return nil, errors.New("Error loading config")
	}
	indexConn, err := vector.ConnectToPinecone(context.Background(), cfg.PineconeAPIKey)
	if err != nil {
		return nil, err
	}

	logger := log.New(os.Stdout, " ", log.Ldate|log.Ltime|log.Lshortfile)

	records, err := vector.BuildSupportRecords(urls)
	if err != nil {
		return nil, err
	}

	pv := vector.NewPineconeVector(indexConn)
	err = pv.UpsertVectors(context.Background(), records)
	if err != nil {
		return nil, err
	}

	app := &Application{
		config:        cfg,
		Logger:        logger,
		PineconeIndex: indexConn,
	}
	return app, nil
}

