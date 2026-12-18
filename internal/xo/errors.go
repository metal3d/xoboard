package xo

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/metal3d/xoboard/internal/i18n"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/apierror"
)

// FriendlyError turns transport and API errors into a sentence suitable for
// the status bar.
func FriendlyError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return i18n.T("Xen Orchestra did not answer in time.")
	}
	if errors.Is(err, context.Canceled) {
		return i18n.T("Request cancelled.")
	}

	if apiErr, ok := apierror.As(err); ok {
		switch apiErr.StatusCode {
		case 401:
			return i18n.T("Authentication refused. Check the token or credentials.")
		case 403:
			return i18n.T("This account is not allowed to read that resource.")
		case 404:
			return i18n.T("The Xen Orchestra REST API is not available at this address.")
		case 422:
			return i18n.T("Xen Orchestra cannot provide live statistics for this object in its current state.")
		case 429:
			return i18n.T("Xen Orchestra is rate limiting requests. Try again shortly.")
		default:
			if apiErr.StatusCode >= 500 {
				return i18n.Tf("Xen Orchestra failed with %s.", apiErr.Status)
			}
			return apiErr.Error()
		}
	}

	var tlsErr *tls.CertificateVerificationError
	if errors.As(err, &tlsErr) {
		return i18n.T("The TLS certificate is not trusted. Fix the certificate or enable “skip TLS verification”.")
	}
	var unknownAuthority x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthority) {
		return i18n.T("The TLS certificate is not trusted. Fix the certificate or enable “skip TLS verification”.")
	}
	var recordErr tls.RecordHeaderError
	if errors.As(err, &recordErr) {
		return i18n.T("This address does not speak TLS. Try http:// or check the port.")
	}

	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		err = urlErr.Err
	}
	var netErr *net.OpError
	if errors.As(err, &netErr) {
		return i18n.Tf("Cannot reach Xen Orchestra: %s", netErr.Err)
	}
	if strings.Contains(err.Error(), "connection refused") {
		return i18n.T("Connection refused. Check the server URL and port.")
	}
	if strings.Contains(err.Error(), "no such host") {
		return i18n.T("Unknown host. Check the server URL.")
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "invalid credentials") || strings.Contains(lower, "too fast authentication tries") {
		return i18n.T("Authentication refused. Check the token or credentials.")
	}
	return err.Error()
}

// IsUnprocessable reports whether XO refused the request because the object is
// in a state that has no live statistics (for example a halted VM).
func IsUnprocessable(err error) bool {
	apiErr, ok := apierror.As(err)
	return ok && apiErr.StatusCode == http.StatusUnprocessableEntity
}

// IsUnsupported reports whether the REST API answered 404/405, which usually
// means the XO version is too old for the requested endpoint.
func IsUnsupported(err error) bool {
	apiErr, ok := apierror.As(err)
	return ok && (apiErr.StatusCode == http.StatusNotFound || apiErr.StatusCode == http.StatusMethodNotAllowed)
}
