// Package kclogin fills in the Keycloak login form, so end-to-end tests can log
// in the way a person does in the browser.
package kclogin

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var formAction = regexp.MustCompile(`(?s)<form[^>]*id="kc-form-login"[^>]*action="([^"]+)"`)

// SubmitCredentials expects loginPage to be the Keycloak login page response and
// posts the credentials to it. The returned response is whatever Keycloak (or
// the redirect chain the client follows) answers.
func SubmitCredentials(c *http.Client, loginPage *http.Response, username, password string) (*http.Response, error) {
	body, err := io.ReadAll(loginPage.Body)
	loginPage.Body.Close()
	if err != nil {
		return nil, err
	}
	m := formAction.FindSubmatch(body)
	if m == nil {
		return nil, fmt.Errorf("formulário de login do Keycloak não encontrado (status %d, url %s)", loginPage.StatusCode, loginPage.Request.URL)
	}
	action := html.UnescapeString(string(m[1]))
	form := url.Values{"username": {username}, "password": {password}, "credentialId": {""}}
	req, err := http.NewRequest(http.MethodPost, action, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.Do(req)
}
