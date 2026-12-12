package photos

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Configure converts bounded, private guest input into the exact data used by
// Photos or its TLS proxy. The caller owns the operation and the atomic writes.
func Configure(args []string, input io.Reader, output io.Writer) error {
	data, err := io.ReadAll(io.LimitReader(input, 1<<20))
	if err != nil {
		return err
	}
	if len(data) == 1<<20 {
		return fmt.Errorf("Photos configuration input exceeds its size limit")
	}
	if len(args) == 1 {
		switch args[0] {
		case "login":
			var admin struct{ Email, Password string }
			if json.Unmarshal(data, &admin) != nil || admin.Email == "" || len(admin.Password) < 32 {
				return fmt.Errorf("invalid recorded Photos owner credentials")
			}
			return json.NewEncoder(output).Encode(map[string]string{"email": admin.Email, "password": admin.Password})
		case "features":
			var features struct{ OAuth, PasswordLogin *bool }
			if json.Unmarshal(data, &features) != nil || features.OAuth == nil || !*features.OAuth ||
				features.PasswordLogin == nil || *features.PasswordLogin {
				return fmt.Errorf("Photos has not confirmed its protected sign-in settings")
			}
			return nil
		}
	}
	if len(args) != 3 || args[0] != "routes" || !householdDomain.MatchString(args[1]) ||
		(args[2] != "true" && args[2] != "false") {
		return fmt.Errorf("invalid Photos configuration operation")
	}
	routes, err := photoRoutes(string(data), args[1], args[2] == "true")
	if err != nil {
		return err
	}
	_, err = io.WriteString(output, routes)
	return err
}

func photoRoutes(source, domain string, portal bool) (string, error) {
	service, middleware := "home", ""
	if !portal {
		service, middleware = "photos", "      middlewares: [home-address]\n"
	}
	routers := fmt.Sprintf("    household-photos:\n      rule: 'Host(`photos.%s`)'\n      service: photos\n      tls: {}\n", domain)
	homeRouter := fmt.Sprintf("    household-home:\n      rule: 'Host(`%s`)'\n      service: %s\n%s      tls: {}\n", domain, service, middleware)
	services := "    photos:\n      loadBalancer:\n        servers: [{url: 'http://127.0.0.1:2283'}]\n"
	const homeService = "    home:\n      loadBalancer:\n        servers: [{url: 'http://127.0.0.1:17882'}]\n"
	existingRouter := strings.Count(source, "\n    household-home:\n")
	existingService := strings.Count(source, "\n    home:\n")
	if existingRouter != 0 || existingService != 0 {
		if !portal || existingRouter != 1 || existingService != 1 ||
			!strings.Contains(source, "\n"+homeRouter) || !strings.Contains(source, "\n"+homeService) {
			return "", fmt.Errorf("the existing household home route differs from the reviewed portal")
		}
	} else {
		routers += homeRouter
		if portal {
			services += homeService
		}
	}
	changes := map[string]string{"routers": routers, "services": services}
	if !portal {
		changes["middlewares"] = "    home-address:\n      redirectRegex:\n        regex: '^(https://)[^/]+/.*$'\n        replacement: 'https://photos." + domain + "/'\n"
	}
	for section, content := range changes {
		marker := "\n  " + section + ":\n"
		if strings.Count(source, marker) != 1 {
			return "", fmt.Errorf("unexpected household proxy configuration")
		}
		source = strings.Replace(source, marker, marker+content, 1)
	}
	return source, nil
}
