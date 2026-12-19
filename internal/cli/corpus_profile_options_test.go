package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/prepaser/erafmt/internal/format"
)

func corpusDialect() (format.Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ERAFMT_CORPUS_DIALECT"))) {
	case "", "common":
		return format.CommonDialect, nil
	case "emuera1824":
		return format.Emuera1824, nil
	case "emee":
		return format.EMEE, nil
	default:
		return format.CommonDialect, fmt.Errorf("ERAFMT_CORPUS_DIALECT must be common, emuera1824, or emee")
	}
}

func reportDialect(dialect format.Dialect) string {
	switch dialect {
	case format.Emuera1824:
		return "emuera1824"
	case format.EMEE:
		return "emee"
	default:
		return "common"
	}
}

func corpusInputEncoding() (inputEncodingKind, string, error) {
	value := strings.TrimSpace(os.Getenv("ERAFMT_CORPUS_INPUT_ENCODING"))
	if value == "" {
		value = "auto"
	}
	kind, err := parseInputEncoding(value)
	if err != nil {
		return kind, value, err
	}
	return kind, strings.ToLower(value), nil
}

func corpusAllowFullwidthSpace() (bool, error) {
	value := strings.TrimSpace(os.Getenv("ERAFMT_CORPUS_ALLOW_FULLWIDTH_SPACE"))
	if value == "" {
		return false, nil
	}
	allow, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("ERAFMT_CORPUS_ALLOW_FULLWIDTH_SPACE must be a boolean")
	}
	return allow, nil
}

func corpusOptions(t *testing.T) (format.Options, inputEncodingKind, string) {
	t.Helper()
	dialect, err := corpusDialect()
	if err != nil {
		t.Fatal(err)
	}
	inputEncoding, inputEncodingName, err := corpusInputEncoding()
	if err != nil {
		t.Fatal(err)
	}
	allowFullwidthSpace, err := corpusAllowFullwidthSpace()
	if err != nil {
		t.Fatal(err)
	}
	var continuationSeparator *string
	if value, ok := os.LookupEnv("ERAFMT_CORPUS_CONTINUATION_SEPARATOR"); ok {
		if err := validateContinuationSeparator(value); err != nil {
			t.Fatal(err)
		}
		continuationSeparator = &value
	}
	return format.Options{Dialect: dialect, AllowFullwidthSpace: allowFullwidthSpace, ContinuationSeparator: continuationSeparator}, inputEncoding, inputEncodingName
}

func preservationOptionsFor(o format.Options) sourcePreservationOptions {
	return sourcePreservationOptions{dialect: o.Dialect, allowFullwidthSpace: o.AllowFullwidthSpace, continuationSeparator: o.ContinuationSeparator}
}
