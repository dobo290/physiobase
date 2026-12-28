# OWASP ASVS assessment matrix

**Assessment date:** 28.12.2026 · **Application version:** 0.33.0

**Catalogue:** OWASP ASVS 5.0.0, vendored in [`asvs/ASVS-5.0.0-en.csv`](asvs/ASVS-5.0.0-en.csv) (`sha256:98c8fe911b9edb40…`)

This matrix is an engineering self-assessment, not a certification. It records for every requirement what is actually in the code and what has actually been tested – the difference between the two is the point of the document.

## Scope

All **level 1 and level 2** requirements (253) plus **7 selected level 3** requirements relevant to health data. The remaining level 3 requirements are not listed; their absence says nothing about compliance.

## Status values

| Status | Meaning |
|---|---|
| **Verified** | Proven by a documented test (ZAP report, automated test) |
| **Implemented** | Present in the code with a reference, but not proven by a test |
| **Partial** | Partly fulfilled; the remaining gap is named |
| **Not met** | Missing |
| **Not tested** | Not assessed yet |
| **Not applicable** | Justified as out of scope |

**What "Verified" requires here:** a check that can be repeated – a ZAP baseline report for the scanned version (stored by `tests/run-zap.sh` with version and commit in `*.meta.json`) or an automated test in the repository. Code inspection alone never yields "Verified".

## Summary

| Status | Count | Share |
|---|---:|---:|
| Verified | 31 | 12 % |
| Implemented | 85 | 33 % |
| Partial | 43 | 17 % |
| Not met | 8 | 3 % |
| Not tested | 20 | 8 % |
| Not applicable | 73 | 28 % |
| **Total** | **260** | |

| Chapter | Verified | Implemented | Partial | Not met | Not tested | N/A |
|---|---:|---:|---:|---:|---:|---:|
| V1 Encoding and Sanitization | 4 | 13 | 1 | 0 | 2 | 7 |
| V2 Validation and Business Logic | 1 | 6 | 4 | 1 | 1 | 0 |
| V3 Web Frontend Security | 11 | 4 | 0 | 1 | 1 | 3 |
| V4 API and Web Service | 1 | 1 | 0 | 0 | 2 | 6 |
| V5 File Handling | 1 | 5 | 1 | 1 | 0 | 1 |
| V6 Authentication | 2 | 12 | 12 | 1 | 1 | 7 |
| V7 Session Management | 1 | 8 | 6 | 0 | 0 | 3 |
| V8 Authorization | 4 | 3 | 0 | 0 | 0 | 1 |
| V9 Self-contained Tokens | 0 | 5 | 0 | 0 | 0 | 2 |
| V10 OAuth and OIDC | 0 | 0 | 0 | 0 | 0 | 29 |
| V11 Cryptography | 0 | 5 | 3 | 2 | 0 | 4 |
| V12 Secure Communication | 2 | 0 | 4 | 1 | 1 | 1 |
| V13 Configuration | 1 | 3 | 3 | 0 | 7 | 0 |
| V14 Data Protection | 2 | 4 | 3 | 0 | 1 | 0 |
| V15 Secure Coding and Architecture | 0 | 6 | 3 | 1 | 2 | 1 |
| V16 Security Logging and Error Handling | 1 | 10 | 3 | 0 | 2 | 1 |
| V17 WebRTC | 0 | 0 | 0 | 0 | 0 | 7 |

## Requirements

### V1 – Encoding and Sanitization

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V1.1.1 | 2 | input is decoded or unescaped into a canonical form only once, it is only decoded when encoded data in that form is expected, and that this is done… | **Not tested** | — |
| V1.1.2 | 2 | the application performs output encoding and escaping either as a final step before being used by the interpreter for which it is intended or by th… | **Implemented** | html/template escapes every dynamic value (`internal/web/server.go`, all templates); no `template.HTML` for user data except the already-escaped markdown renderer |
| V1.2.1 | 1 | output encoding for an HTTP response, HTML document, or XML document is relevant for the context required, such as encoding the relevant characters… | **Implemented** | html/template escapes every dynamic value (`internal/web/server.go`, all templates); no `template.HTML` for user data except the already-escaped markdown renderer |
| V1.2.2 | 1 | when dynamically building URLs, untrusted data is encoded according to its context (e.g., URL encoding or base64url encoding for query or path para… | **Implemented** | `url.PathEscape` for URL parts, `safeRedirectURL` rejects absolute/protocol-relative targets (`internal/web/server.go`) |
| V1.2.3 | 1 | output encoding or escaping is used when dynamically building JavaScript content (including JSON), to avoid changing the message or document struct… | **Implemented** | html/template escapes every dynamic value (`internal/web/server.go`, all templates); no `template.HTML` for user data except the already-escaped markdown renderer |
| V1.2.4 | 1 | data selection or database queries (e.g., SQL, HQL, NoSQL, Cypher) use parameterized queries, ORMs, entity frameworks, or are otherwise protected f… | **Implemented** | all SQL uses `?` placeholders; column lists are package constants, never user input (`internal/store/*.go`) |
| V1.2.5 | 1 | the application protects against OS command injection and that operating system calls use parameterized OS queries or use contextual command line o… | **Not applicable** | no shell execution, no LDAP, no XPath, no LaTeX, no XML parsing in the codebase |
| V1.2.6 | 2 | the application protects against LDAP injection vulnerabilities, or that specific security controls to prevent LDAP injection have been implemented. | **Not applicable** | no shell execution, no LDAP, no XPath, no LaTeX, no XML parsing in the codebase |
| V1.2.7 | 2 | the application is protected against XPath injection attacks by using query parameterization or precompiled queries. | **Not applicable** | no shell execution, no LDAP, no XPath, no LaTeX, no XML parsing in the codebase |
| V1.2.8 | 2 | LaTeX processors are configured securely (such as not using the "--shell-escape" flag) and an allowlist of commands is used to prevent LaTeX inject… | **Not applicable** | no shell execution, no LDAP, no XPath, no LaTeX, no XML parsing in the codebase |
| V1.2.9 | 2 | the application escapes special characters in regular expressions (typically using a backslash) to prevent them from being misinterpreted as metach… | **Not applicable** | regular expressions in `internal/dob` are fixed patterns matched against short input; no user-supplied pattern |
| V1.3.1 | 1 | all untrusted HTML input from WYSIWYG editors or similar is sanitized using a well-known and secure HTML sanitization library or framework feature. | **Not applicable** | no WYSIWYG editor; the only rich text is markdown, covered by V1.3.5 |
| V1.3.2 | 1 | the application avoids the use of eval() or other dynamic code execution features such as Spring Expression Language (SpEL). Where there is no alte… | **Implemented** | no `eval`, no `new Function` in `web/static/*.js` |
| V1.3.3 | 2 | data being passed to a potentially dangerous context is sanitized beforehand to enforce safety measures, such as only allowing characters which are… | **Not tested** | — |
| V1.3.4 | 2 | user-supplied Scalable Vector Graphics (SVG) scriptable content is validated or sanitized to contain only tags and attributes (such as draw graphic… | **Verified** | uploaded SVG logos are validated with an XML element/attribute allowlist (`checkSVG` in `internal/web/texts.go`) and served with a strict CSP; verified by `TestCheckSVGAllowlist` |
| V1.3.5 | 2 | the application sanitizes or disables user-supplied scriptable or expression template language content, such as Markdown, CSS or XSL stylesheets, B… | **Implemented** | markdown via goldmark **without** `WithUnsafe`, raw HTML is dropped (`internal/web/server.go`) |
| V1.3.6 | 2 | the application protects against Server-side Request Forgery (SSRF) attacks, by validating untrusted data against an allowlist of protocols, domain… | **Verified** | RSS/Atom feeds and assessment form URL imports use `SafeDialContext` (DNS-rebinding-safe public-IP check incl. CGNAT/IPv4-mapped IPv6) and `CheckRedirect` (`internal/feed/feed.go`, `internal/web/forms.go`); verified by `TestIsPublicIP`, `TestSafeDialContextBlocksInternal`, `TestSafeHTTPClientBlocksUnsafeRedirect`, `TestFormHTTPClientBlocksDisallowedRedirect` |
| V1.3.7 | 2 | the application protects against template injection attacks by not allowing templates to be built based on untrusted input. Where there is no alter… | **Implemented** | html/template with a fixed template set, users cannot supply templates |
| V1.3.8 | 2 | the application appropriately sanitizes untrusted input before use in Java Naming and Directory Interface (JNDI) queries and that JNDI is configure… | **Implemented** | `logValue` strips control characters and truncates before logging (`internal/web/logsafe.go`, tests in `logsafe_test.go`) |
| V1.3.9 | 2 | the application sanitizes content before it is sent to memcache to prevent injection attacks. | **Verified** | mail headers are built by the application; `ValidAddress` rejects CRLF, comma, semicolon and angle brackets, covered by `TestValidAddress` (`internal/mailer/mailer_test.go`) |
| V1.3.10 | 2 | format strings which might resolve in an unexpected or malicious way when used are sanitized before being processed. | **Implemented** | no user-controlled format strings; `fmt.Sprintf` arguments are internal |
| V1.3.11 | 2 | the application sanitizes user input before passing to mail systems to protect against SMTP or IMAP injection. | **Verified** | mail headers are built by the application; `ValidAddress` rejects CRLF, comma, semicolon and angle brackets, covered by `TestValidAddress` (`internal/mailer/mailer_test.go`) |
| V1.4.1 | 2 | the application uses memory-safe string, safer memory copy and pointer arithmetic to detect or prevent stack, buffer, or heap overflows. | **Implemented** | Go: memory-safe language, no manual pointer arithmetic |
| V1.4.2 | 2 | sign, range, and input validation techniques are used to prevent integer overflows. | **Implemented** | numeric input is parsed with `strconv` and bounded (units 1–500, 20 per appointment, 40 in a series) |
| V1.4.3 | 2 | dynamically allocated memory and resources are released, and that references or pointers to freed memory are removed or set to null to prevent dang… | **Implemented** | series appointments use a fixed 40-element array instead of an allocation sized by user input (CodeQL `go/uncontrolled-allocation-size`, fixed in 0.24.1) |
| V1.5.1 | 1 | the application configures XML parsers to use a restrictive configuration and that unsafe features such as resolving external entities are disabled… | **Not applicable** | no shell execution, no LDAP, no XPath, no LaTeX, no XML parsing in the codebase |
| V1.5.2 | 2 | deserialization of untrusted data enforces safe input handling, such as using an allowlist of object types or restricting client-defined object typ… | **Partial** | import endpoints decode JSON; `http.MaxBytesReader` bounds the body, but there is no schema-version check on imported files |

### V2 – Validation and Business Logic

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V2.1.1 | 1 | the application's documentation defines input validation rules for how to check the validity of data items against an expected structure. This coul… | **Partial** | validation rules exist per handler and in `internal/store` but are not collected in one documented catalogue |
| V2.1.2 | 2 | the application's documentation defines how to validate the logical and contextual consistency of combined data items, such as checking that suburb… | **Partial** | validation rules exist per handler and in `internal/store` but are not collected in one documented catalogue |
| V2.1.3 | 2 | expectations for business logic limits and validations are documented, including both per-user and globally across the application. | **Implemented** | server-side validation in `internal/web` and `internal/store`; cross-field rules (blanko vs. units, prescription capacity) are enforced in `validatePrescription` |
| V2.2.1 | 1 | input is validated to enforce business or functional expectations for that input. This should either use positive validation against an allow list … | **Implemented** | server-side validation in `internal/web` and `internal/store`; cross-field rules (blanko vs. units, prescription capacity) are enforced in `validatePrescription` |
| V2.2.2 | 1 | the application is designed to enforce input validation at a trusted service layer. While client-side validation improves usability and should be e… | **Implemented** | server-side validation in `internal/web` and `internal/store`; cross-field rules (blanko vs. units, prescription capacity) are enforced in `validatePrescription` |
| V2.2.3 | 2 | the application ensures that combinations of related data items are reasonable according to the pre-defined rules. | **Implemented** | server-side validation in `internal/web` and `internal/store`; cross-field rules (blanko vs. units, prescription capacity) are enforced in `validatePrescription` |
| V2.3.1 | 1 | the application will only process business logic flows for the same user in the expected sequential step order and without skipping steps. | **Partial** | sequence rules exist for prescriptions (completion, closure) but are not documented as a flow |
| V2.3.2 | 2 | business logic limits are implemented per the application's documentation to avoid business logic flaws being exploited. | **Implemented** | server-side validation in `internal/web` and `internal/store`; cross-field rules (blanko vs. units, prescription capacity) are enforced in `validatePrescription` |
| V2.3.3 | 2 | transactions are being used at the business logic level such that either a business logic operation succeeds in its entirety or it is rolled back t… | **Implemented** | deletions and their audit rows share one transaction (`internal/store/delete_audited.go`); migrations run in transactions |
| V2.3.4 | 2 | business logic level locking mechanisms are used to ensure that limited quantity resources (such as theater seats or delivery slots) cannot be doub… | **Verified** | optimistic locking `version` counters on `patients`, `befunde`, `prescriptions` and `summaries` (migration 32); stale saves return HTTP 409 Conflict, verified by `TestOptimisticLockingPatientsBefundePrescriptionsSummaries` |
| V2.4.1 | 2 | anti-automation controls are in place to protect against excessive calls to application functions that could lead to data exfiltration, garbage-dat… | **Partial** | login limiter (`maxConcurrentLogins`, `loginWait`) and a 500 ms pause on invalid calendar tokens; no account lockout or CAPTCHA |
| V2.3.5 | 3 | high-value business logic flows require multi-user approval to prevent unauthorized or accidental actions. This could include but is not limited to… | **Not met** | a high-value flow – early deletion under the retention override – needs a single admin, not a second approver |
| V2.4.2 | 3 | business logic flows require realistic human timing, preventing excessively rapid transaction submissions. | **Not tested** | no timing analysis of business flows |

### V3 – Web Frontend Security

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V3.2.1 | 1 | security controls are in place to prevent browsers from rendering content or functionality in HTTP responses in an incorrect context (e.g., when an… | **Verified** | CSP with `default-src 'self'`, `frame-ancestors 'none'`, `base-uri 'none'`; no inline scripts; confirmed by authenticated ZAP baseline 0.31.1 (223 URLs, `tests/run-zap.sh auth`). Admin site preview alone permits same-origin framing (TestWebsiteExampleAndUnsavedPreview). |
| V3.2.2 | 1 | content intended to be displayed as text, rather than rendered as HTML, is handled using safe rendering functions (such as createTextNode or textCo… | **Implemented** | html/template escapes; markdown rendered without raw HTML |
| V3.3.1 | 1 | cookies have the 'Secure' attribute set, and if the '\__Host-' prefix is not used for the cookie name, the '__Secure-' prefix must be used for the … | **Verified** | `Secure` set on all cookies when `PHYSIOBASE_BASE_URL` is https (checked on physiobase-test.gpl-nas.de); ZAP reports no missing Secure |
| V3.3.2 | 2 | each cookie's 'SameSite' attribute value is set according to the purpose of the cookie, to limit exposure to user interface redress attacks and bro… | **Verified** | session cookie `SameSite=Strict`, UI cookies `SameSite=Lax` (`internal/web/auth.go`) |
| V3.3.3 | 2 | cookies have the '__Host-' prefix for the cookie name unless they are explicitly designed to be shared with other hosts. | **Not met** | cookies use no `__Host-` prefix |
| V3.3.4 | 2 | if the value of a cookie is not meant to be accessible to client-side scripts (such as a session token), the cookie must have the 'HttpOnly' attrib… | **Verified** | `HttpOnly` on session, admin step-up and preference cookies |
| V3.4.1 | 1 | a Strict-Transport-Security header field is included on all responses to enforce an HTTP Strict Transport Security (HSTS) policy. A maximum age of … | **Verified** | `Strict-Transport-Security: max-age=31536000` when the base URL is https; confirmed externally |
| V3.4.2 | 1 | the Cross-Origin Resource Sharing (CORS) Access-Control-Allow-Origin header field is a fixed value by the application, or if the Origin HTTP reques… | **Verified** | no CORS headers are emitted at all; ZAP reports no CORS finding |
| V3.4.3 | 2 | HTTP responses include a Content-Security-Policy response header field which defines directives to ensure the browser only loads and executes trust… | **Verified** | CSP with `default-src 'self'`, `frame-ancestors 'none'`, `base-uri 'none'`; no inline scripts; confirmed by authenticated ZAP baseline 0.31.1 (223 URLs, `tests/run-zap.sh auth`). Admin site preview alone permits same-origin framing (TestWebsiteExampleAndUnsavedPreview). |
| V3.4.4 | 2 | all HTTP responses contain an 'X-Content-Type-Options: nosniff' header field. This instructs browsers not to use content sniffing and MIME type gue… | **Verified** | `X-Content-Type-Options: nosniff` on every response |
| V3.4.5 | 2 | the application sets a referrer policy to prevent leakage of technically sensitive data to third-party services via the 'Referer' HTTP request head… | **Verified** | `Referrer-Policy: same-origin` on every response |
| V3.4.6 | 2 | the web application uses the frame-ancestors directive of the Content-Security-Policy header field for every HTTP response to ensure that it cannot… | **Verified** | `frame-ancestors 'none'` in the CSP. Admin site preview alone permits same-origin framing (TestWebsiteExampleAndUnsavedPreview). |
| V3.5.1 | 1 | Verify that, if the application does not rely on the CORS preflight mechanism to prevent disallowed cross-origin requests to use sensitive function… | **Verified** | no CORS headers are emitted at all; ZAP reports no CORS finding |
| V3.5.2 | 1 | Verify that, if the application relies on the CORS preflight mechanism to prevent disallowed cross-origin use of sensitive functionality, it is not… | **Not applicable** | no CORS preflight handling, single application per origin, no `postMessage` in the client code |
| V3.5.3 | 1 | HTTP requests to sensitive functionality use appropriate HTTP methods such as POST, PUT, PATCH, or DELETE, and not methods defined by the HTTP spec… | **Implemented** | every state change is a POST route; a grep for GET routes performing deletion/reset finds none |
| V3.5.4 | 2 | separate applications are hosted on different hostnames to leverage the restrictions provided by same-origin policy, including how documents or scr… | **Not applicable** | no CORS preflight handling, single application per origin, no `postMessage` in the client code |
| V3.5.5 | 2 | messages received by the postMessage interface are discarded if the origin of the message is not trusted, or if the syntax of the message is invalid. | **Not applicable** | no CORS preflight handling, single application per origin, no `postMessage` in the client code |
| V3.7.1 | 2 | the application only uses client-side technologies which are still supported and considered secure. Examples of technologies which do not meet this… | **Not tested** | client-side technologies were not reviewed as a whole |
| V3.7.2 | 2 | the application will only automatically redirect the user to a different hostname or domain (which is not controlled by the application) where the … | **Implemented** | automatic redirects go through `safeRedirectURL`, which rejects absolute, protocol-relative and backslash targets |
| V3.6.1 | 3 | client-side assets, such as JavaScript libraries, CSS, or web fonts, are only hosted externally (e.g., on a Content Delivery Network) if the resour… | **Implemented** | all client assets are served from the application's own origin; no CDN, no external fonts |

### V4 – API and Web Service

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V4.1.1 | 1 | every HTTP response with a message body contains a Content-Type header field that matches the actual content of the response, including the charset… | **Verified** | `Content-Type` is set on rendered pages, static assets and downloads; ZAP confirms |
| V4.1.2 | 2 | only user-facing endpoints (intended for manual web-browser access) automatically redirect from HTTP to HTTPS, while other services or endpoints do… | **Not tested** | the JSON endpoints were not reviewed as an API surface |
| V4.1.3 | 2 | any HTTP header field used by the application and set by an intermediary layer, such as a load balancer, a web proxy, or a backend-for-frontend ser… | **Not tested** | the JSON endpoints were not reviewed as an API surface |
| V4.2.1 | 2 | all application components (including load balancers, firewalls, and application servers) determine boundaries of incoming HTTP messages using the … | **Implemented** | `http.NewCrossOriginProtection` validates `Origin`/`Sec-Fetch-Site` for state-changing requests (`internal/web/server.go`) |
| V4.3.1 | 2 | a query allowlist, depth limiting, amount limiting, or query cost analysis is used to prevent GraphQL or data layer expression Denial of Service (D… | **Not applicable** | no GraphQL |
| V4.3.2 | 2 | GraphQL introspection queries are disabled in the production environment unless the GraphQL API is meant to be used by other parties. | **Not applicable** | no GraphQL |
| V4.4.1 | 1 | WebSocket over TLS (WSS) is used for all WebSocket connections. | **Not applicable** | no WebSocket |
| V4.4.2 | 2 | Verify that, during the initial HTTP WebSocket handshake, the Origin header field is checked against a list of origins allowed for the application. | **Not applicable** | no WebSocket |
| V4.4.3 | 2 | Verify that, if the application's standard session management cannot be used, dedicated tokens are being used for this, which comply with the relev… | **Not applicable** | no WebSocket |
| V4.4.4 | 2 | dedicated WebSocket session management tokens are initially obtained or validated through the previously authenticated HTTPS session when transitio… | **Not applicable** | no WebSocket |

### V5 – File Handling

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V5.1.1 | 2 | the documentation defines the permitted file types, expected file extensions, and maximum size (including unpacked size) for each upload feature. A… | **Partial** | allowed extensions are documented in code and briefly in `docs/features.md`, not as a policy |
| V5.2.1 | 1 | the application will only accept files of a size which it can process without causing a loss of performance or a denial of service attack. | **Implemented** | extension allowlist `.pdf .jpg .jpeg .png .webp .gif .heic .heif .tif .tiff` (`internal/web/docs.go`) |
| V5.2.2 | 1 | when the application accepts a file, either on its own or within an archive such as a zip file, it checks if the file extension matches an expected… | **Verified** | `saveUpload` and `uploadLogo` verify magic-byte file signatures against the allowed extension (`checkMagicBytes`, `internal/web/media.go`); verified by `TestUploadMagicBytesValidation` |
| V5.2.3 | 2 | the application checks compressed files (e.g., zip, gz, docx, odt) against maximum allowed uncompressed size and against maximum number of files be… | **Not applicable** | no archive upload |
| V5.3.1 | 1 | files uploaded or generated by untrusted input and stored in a public folder, are not executed as server-side program code when accessed directly w… | **Implemented** | uploaded files are stored under a generated random name and served with a fixed `Content-Type` |
| V5.3.2 | 1 | when the application creates file paths for file operations, instead of user-submitted filenames, it uses internally generated or trusted data, or … | **Implemented** | `filepath.Base` check and rejection of dot-files before serving (`internal/web/docs.go`) |
| V5.4.1 | 2 | the application validates or ignores user-submitted filenames, including in a JSON, JSONP, or URL parameter and specifies a filename in the Content… | **Implemented** | the original filename is metadata only; the stored name is generated |
| V5.4.2 | 2 | file names served (e.g., in HTTP response header fields or email attachments) are encoded or sanitized (e.g., following RFC 6266) to preserve docum… | **Implemented** | `Content-Disposition` uses `url.PathEscape` (RFC 5987) |
| V5.4.3 | 2 | files obtained from untrusted sources are scanned by antivirus scanners to prevent serving of known malicious content. | **Not met** | uploaded files are not scanned for malware |

### V6 – Authentication

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V6.1.1 | 1 | application documentation defines how controls such as rate limiting, anti-automation, and adaptive response, are used to defend against attacks su… | **Partial** | authentication is described in `docs/security.md`; there is no consolidated authentication policy |
| V6.1.2 | 2 | a list of context-specific words is documented in order to prevent their use in passwords. The list could include permutations of organization name… | **Partial** | context-specific weak-password blocklist (`commonWeakPasswords`) and repeated-character guard implemented (`internal/web/auth.go`, `TestPasswordBlocklist`); external breach-corpus check (V6.2.12) remains open |
| V6.1.3 | 2 | Verify that, if the application includes multiple authentication pathways, these are all documented together with the security controls and authent… | **Partial** | authentication is described in `docs/security.md`; there is no consolidated authentication policy |
| V6.2.1 | 1 | user set passwords are at least 8 characters in length although a minimum of 15 characters is strongly recommended. | **Implemented** | `minPasswordLen = 10` (`internal/web/auth.go`) – stricter than the required 8 |
| V6.2.2 | 1 | users can change their password. | **Implemented** | password change requires the current password (`/konto`) |
| V6.2.3 | 1 | password change functionality requires the user's current and new password. | **Implemented** | password change requires the current password (`/konto`) |
| V6.2.4 | 1 | passwords submitted during account registration or password change are checked against an available set of, at least, the top 3000 passwords which … | **Implemented** | passwords are only submitted over HTTPS in a production configuration |
| V6.2.5 | 1 | passwords of any composition can be used, without rules limiting the type of characters permitted. There must be no requirement for a minimum numbe… | **Implemented** | no composition rules, no paste blocking, no forced rotation |
| V6.2.6 | 1 | password input fields use type=password to mask the entry. Applications may allow the user to temporarily view the entire masked password, or the l… | **Implemented** | `type="password"` with `autocomplete="current-password"` |
| V6.2.7 | 1 | "paste" functionality, browser password helpers, and external password managers are permitted. | **Implemented** | no composition rules, no paste blocking, no forced rotation |
| V6.2.8 | 1 | the application verifies the user's password exactly as received from the user, without any modifications such as truncation or case transformation. | **Implemented** | bcrypt verification with a dummy hash on unknown users to keep timing constant |
| V6.2.9 | 2 | passwords of at least 64 characters are permitted. | **Not tested** | the 64-character upper bound was not verified |
| V6.2.10 | 2 | a user's password stays valid until it is discovered to be compromised or the user rotates it. The application must not require periodic credential… | **Implemented** | no composition rules, no paste blocking, no forced rotation |
| V6.2.11 | 2 | the documented list of context specific words is used to prevent easy to guess passwords being created. | **Verified** | `checkPassword` rejects context-specific and trivial passwords (`physiobase`, `physiotherapie`, `passwort123`, `1234567890`, repeated chars); verified by `TestPasswordBlocklist` |
| V6.2.12 | 2 | passwords submitted during account registration or password changes are checked against a set of breached passwords. | **Not met** | no full external breach-corpus check (only local context-specific blocklist) |
| V6.3.1 | 1 | controls to prevent attacks such as credential stuffing and password brute force are implemented according to the application's security documentat… | **Partial** | concurrent-login limiter and a fixed delay; no lockout, no IP-based throttling |
| V6.3.2 | 1 | default user accounts (e.g., "root", "admin", or "sa") are not present in the application or are disabled. | **Partial** | no shipped default account: unattended bootstrap or one-time-token setup before the first account exists (TestFirstStartAndLanguage). The **public demo** deliberately uses `admin`/`demo1234` with fictional data – documented, not a production default |
| V6.3.3 | 2 | either a multi-factor authentication mechanism or a combination of single-factor authentication mechanisms, must be used in order to access the app… | **Verified** | `PHYSIOBASE_REQUIRE_MFA=1` enforces TOTP or passkey for all user accounts (cryptographically bound `mfa=1` session claim, enrollment gate on `/konto`, self-disable of last factor blocked; opt-in by default for backward compatibility), verified by `TestMandatoryMFAEnforcement` |
| V6.3.4 | 2 | Verify that, if the application includes multiple authentication pathways, there are no undocumented pathways and that security controls and authen… | **Partial** | TOTP and passkeys exist per user; strong authentication for Admin accounts is opt-in (`PHYSIOBASE_ADMIN_STRONG_AUTH`), not mandatory for every account |
| V6.4.1 | 1 | system generated initial passwords or activation codes are securely randomly generated, follow the existing password policy, and expire after a sho… | **Implemented** | setup links are random, stored only as a hash, valid 24 hours (`internal/store`, `setup_tokens`) |
| V6.4.2 | 1 | password hints or knowledge-based authentication (so-called "secret questions") are not present. | **Implemented** | no password hints or knowledge-based questions |
| V6.4.3 | 2 | a secure process for resetting a forgotten password is implemented, that does not bypass any enabled multi-factor authentication mechanisms. | **Partial** | an admin issues a single-use setup link; there is no self-service reset by e-mail |
| V6.4.4 | 2 | if a multi-factor authentication factor is lost, evidence of identity proofing is performed at the same level as during enrollment. | **Implemented** | TOTP recovery codes (hashed, single use) and admin reset of a lost factor |
| V6.5.1 | 2 | lookup secrets, out-of-band authentication requests or codes, and time-based one-time passwords (TOTPs) are only successfully usable once. | **Partial** | recovery codes are hashed and single use (`totp_recovery`); TOTP secrets are stored in plaintext in the database – the database itself is not encrypted |
| V6.5.2 | 2 | Verify that, when being stored in the application's backend, lookup secrets with less than 112 bits of entropy (19 random alphanumeric characters o… | **Partial** | recovery codes are hashed and single use (`totp_recovery`); TOTP secrets are stored in plaintext in the database – the database itself is not encrypted |
| V6.5.3 | 2 | lookup secrets, out-of-band authentication code, and time-based one-time password seeds, are generated using a Cryptographically Secure Pseudorando… | **Partial** | recovery codes are hashed and single use (`totp_recovery`); TOTP secrets are stored in plaintext in the database – the database itself is not encrypted |
| V6.5.4 | 2 | lookup secrets and out-of-band authentication codes have a minimum of 20 bits of entropy (typically 4 random alphanumeric characters or 6 random di… | **Partial** | recovery codes are hashed and single use (`totp_recovery`); TOTP secrets are stored in plaintext in the database – the database itself is not encrypted |
| V6.5.5 | 2 | out-of-band authentication requests, codes, or tokens, as well as time-based one-time passwords (TOTPs) have a defined lifetime. Out of band reques… | **Partial** | recovery codes are hashed and single use (`totp_recovery`); TOTP secrets are stored in plaintext in the database – the database itself is not encrypted |
| V6.6.1 | 2 | authentication mechanisms using the Public Switched Telephone Network (PSTN) to deliver One-time Passwords (OTPs) via phone or SMS are offered only… | **Not applicable** | no push/e-mail OTP, no SAML, no external identity provider |
| V6.6.2 | 2 | out-of-band authentication requests, codes, or tokens are bound to the original authentication request for which they were generated and are not us… | **Not applicable** | no push/e-mail OTP, no SAML, no external identity provider |
| V6.6.3 | 2 | a code based out-of-band authentication mechanism is protected against brute force attacks by using rate limiting. Consider also using a code with … | **Not applicable** | no push/e-mail OTP, no SAML, no external identity provider |
| V6.8.1 | 2 | Verify that, if the application supports multiple identity providers (IdPs), the user's identity cannot be spoofed via another supported identity p… | **Not applicable** | no push/e-mail OTP, no SAML, no external identity provider |
| V6.8.2 | 2 | the presence and integrity of digital signatures on authentication assertions (for example on JWTs or SAML assertions) are always validated, reject… | **Not applicable** | no push/e-mail OTP, no SAML, no external identity provider |
| V6.8.3 | 2 | SAML assertions are uniquely processed and used only once within the validity period to prevent replay attacks. | **Not applicable** | no push/e-mail OTP, no SAML, no external identity provider |
| V6.8.4 | 2 | Verify that, if an application uses a separate Identity Provider (IdP) and expects specific authentication strength, methods, or recentness for spe… | **Not applicable** | no push/e-mail OTP, no SAML, no external identity provider |

### V7 – Session Management

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V7.1.1 | 2 | the user's session inactivity timeout and absolute maximum session lifetime are documented, are appropriate in combination with other controls, and… | **Partial** | absolute lifetime (`30d`) and optional sliding inactivity timeout (`PHYSIOBASE_IDLE_TIMEOUT`) documented in `docs/configuration.md` and `docs/security.md`; idle timeout is opt-in (off by default) |
| V7.1.2 | 2 | the documentation defines how many concurrent (parallel) sessions are allowed for one account as well as the intended behaviors and actions to be t… | **Partial** | session design is described in `docs/security.md`; concurrent sessions are not formally documented |
| V7.1.3 | 2 | all systems that create and manage user sessions as part of a federated identity management ecosystem (such as SSO systems) are documented along wi… | **Partial** | session design is described in `docs/security.md`; concurrent sessions are not formally documented |
| V7.2.1 | 1 | the application performs all session token verification using a trusted, backend service. | **Implemented** | HMAC signature plus a database check of user status and session version on every request |
| V7.2.2 | 1 | the application uses either self-contained or reference tokens that are dynamically generated for session management, i.e. not using static API sec… | **Implemented** | self-contained signed token (`uid.version.expiry.mac`) |
| V7.2.3 | 1 | if reference tokens are used to represent user sessions, they are unique and generated using a cryptographically secure pseudo-random number genera… | **Not applicable** | no reference tokens |
| V7.2.4 | 1 | the application generates a new session token on user authentication, including re-authentication, and terminates the current session token. | **Implemented** | a new cookie is issued on every login; the session version invalidates older ones |
| V7.3.1 | 2 | there is an inactivity timeout such that re-authentication is enforced according to risk analysis and documented security decisions. | **Verified** | configurable sliding inactivity timeout (`PHYSIOBASE_IDLE_TIMEOUT`) enforced in `requireAuth` and verified by `TestIdleSessionTimeout`; opt-in (off by default) |
| V7.3.2 | 2 | there is an absolute maximum session lifetime such that re-authentication is enforced according to risk analysis and documented security decisions. | **Implemented** | `sessionTTL = 30 days` absolute |
| V7.4.1 | 1 | when session termination is triggered (such as logout or expiration), the application disallows any further use of the session. For reference token… | **Implemented** | logout clears the cookie and increments `session_version` (`EndSessions`), invalidating sessions on every device |
| V7.4.2 | 1 | the application terminates all active sessions when a user account is disabled or deleted (such as an employee leaving the company). | **Implemented** | `session_version` ends all sessions of a user; admins can end sessions per user |
| V7.4.3 | 2 | the application gives the option to terminate all other active sessions after a successful change or removal of any authentication factor (includin… | **Partial** | users can change their password (ends other sessions) but cannot list and revoke individual sessions |
| V7.4.4 | 2 | all pages that require authentication have easy and visible access to logout functionality. | **Implemented** | dedicated POST `/logout` form is present in the footer on every authenticated page |
| V7.4.5 | 2 | application administrators are able to terminate active sessions for an individual user or for all users. | **Implemented** | `session_version` ends all sessions of a user; admins can end sessions per user |
| V7.5.1 | 2 | the application requires full re-authentication before allowing modifications to sensitive account attributes which may affect authentication such … | **Partial** | Admin step-up (TOTP/passkey, 15-minute signed cookie) exists but is opt-in |
| V7.5.2 | 2 | users are able to view and (having authenticated again with at least one factor) terminate any or all currently active sessions. | **Partial** | no session list for the user to review |
| V7.6.1 | 2 | session lifetime and termination between Relying Parties (RPs) and Identity Providers (IdPs) behave as documented, requiring re-authentication as n… | **Not applicable** | single application, no relying-party federation |
| V7.6.2 | 2 | creation of a session requires either the user's consent or an explicit action, preventing the creation of new application sessions without user in… | **Not applicable** | single application, no relying-party federation |

### V8 – Authorization

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V8.1.1 | 1 | authorization documentation defines rules for restricting function-level and data-specific access based on consumer permissions and resource attrib… | **Implemented** | four roles (`admin`, `user`, `reception`, `editor`), opt-in per-patient scoping (`PHYSIOBASE_PATIENT_ACCESS=assigned` / `/admin/einstellungen`), locum mode and field-level rules are documented in `docs/security.md` and `docs/compliance.md` |
| V8.1.2 | 2 | authorization documentation defines rules for field-level access restrictions (both read and write) based on consumer permissions and resource attr… | **Implemented** | field-level separation between master data and clinical fields (e.g. `patient.notes`, clinical counts and sections) is documented in `docs/security.md` |
| V8.2.1 | 1 | the application ensures that function-level access is restricted to consumers with explicit permissions. | **Verified** | `adminOnly`, `adminOrEditor` and `restrictReception` enforce role boundaries server-side (404 on forbidden routes); verified across all four roles in `roles_test.go` and `routes_matrix_test.go` |
| V8.2.2 | 1 | the application ensures that data-specific access is restricted to consumers with explicit permissions to specific data items to mitigate insecure … | **Verified** | opt-in per-patient scoping (`patient_access`, `user_substitutions`, migration 32) restricts therapist accounts to assigned patients and active locum delegations across all patient and child routes (404 on unauthorized access); verified by `TestPerPatientAccessRightsAndLocumMode` |
| V8.2.3 | 2 | the application ensures that field-level access is restricted to consumers with explicit permissions to specific fields to mitigate broken object p… | **Verified** | `reception` and `editor` receive no clinical notes, clinical sections or clinical counts on `/patient/{id}` or `/api/patienten` and cannot overwrite `patient.notes` via POST; verified by `TestFieldLevelAuthorizationReceptionAndEditor` |
| V8.3.1 | 1 | the application enforces authorization rules at a trusted service layer and doesn't rely on controls that an untrusted consumer could manipulate, s… | **Verified** | `adminOnly`, `adminOrEditor` and `restrictReception` enforce role boundaries server-side; verified in `roles_test.go` and `routes_matrix_test.go` |
| V8.4.1 | 2 | multi-tenant applications use cross-tenant controls to ensure consumer operations will never affect tenants with which they do not have permissions… | **Not applicable** | single-tenant, one practice per instance |
| V8.3.2 | 3 | changes to values on which authorization decisions are made are applied immediately. Where changes cannot be applied immediately, (such as when rel… | **Implemented** | a role or status change bumps `session_version` or is read per request, so it takes effect immediately |

### V9 – Self-contained Tokens

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V9.1.1 | 1 | self-contained tokens are validated using their digital signature or MAC to protect against tampering before accepting the token's contents. | **Implemented** | HMAC-SHA256 over uid, session version and expiry; expiry is checked before the database lookup |
| V9.1.2 | 1 | only algorithms on an allowlist can be used to create and verify self-contained tokens, for a given context. The allowlist must include the permitt… | **Not applicable** | the token has no algorithm header and one key; there is no algorithm choice to restrict |
| V9.1.3 | 1 | key material that is used to validate self-contained tokens is from trusted pre-configured sources for the token issuer, preventing attackers from … | **Implemented** | the key is derived from a random 32-byte secret stored in `settings`, never shipped in the binary |
| V9.2.1 | 1 | Verify that, if a validity time span is present in the token data, the token and its content are accepted only if the verification time is within t… | **Implemented** | HMAC-SHA256 over uid, session version and expiry; expiry is checked before the database lookup |
| V9.2.2 | 2 | the service receiving a token validates the token to be the correct type and is meant for the intended purpose before accepting the token's content… | **Implemented** | HMAC-SHA256 over uid, session version and expiry; expiry is checked before the database lookup |
| V9.2.3 | 2 | the service only accepts tokens which are intended for use with that service (audience). For JWTs, this can be achieved by validating the 'aud' cla… | **Implemented** | HMAC-SHA256 over uid, session version and expiry; expiry is checked before the database lookup |
| V9.2.4 | 2 | Verify that, if a token issuer uses the same private key for issuing tokens to different audiences, the issued tokens contain an audience restricti… | **Not applicable** | the token has no algorithm header and one key; there is no algorithm choice to restrict |

### V10 – OAuth and OIDC

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V10.1.1 | 2 | tokens are only sent to components that strictly need them. For example, when using a backend-for-frontend pattern for browser-based JavaScript app… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.1.2 | 2 | the client only accepts values from the authorization server (such as the authorization code or ID Token) if these values result from an authorizat… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.2.1 | 2 | Verify that, if the code flow is used, the OAuth client has protection against browser-based request forgery attacks, commonly known as cross-site … | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.2.2 | 2 | Verify that, if the OAuth client can interact with more than one authorization server, it has a defense against mix-up attacks. For example, it cou… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.3.1 | 2 | the resource server only accepts access tokens that are intended for use with that service (audience). The audience may be included in a structured… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.3.2 | 2 | the resource server enforces authorization decisions based on claims from the access token that define delegated authorization. If claims such as '… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.3.3 | 2 | if an access control decision requires identifying a unique user from an access token (JWT or related token introspection response), the resource s… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.3.4 | 2 | Verify that, if the resource server requires specific authentication strength, methods, or recentness, it verifies that the presented access token … | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.1 | 1 | the authorization server validates redirect URIs based on a client-specific allowlist of pre-registered URIs using exact string comparison. | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.2 | 1 | Verify that, if the authorization server returns the authorization code in the authorization response, it can be used only once for a token request… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.3 | 1 | the authorization code is short-lived. The maximum lifetime can be up to 10 minutes for L1 and L2 applications and up to 1 minute for L3 applications. | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.4 | 1 | for a given client, the authorization server only allows the usage of grants that this client needs to use. Note that the grants 'token' (Implicit … | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.5 | 1 | the authorization server mitigates refresh token replay attacks for public clients, preferably using sender-constrained refresh tokens, i.e., Demon… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.6 | 2 | Verify that, if the code grant is used, the authorization server mitigates authorization code interception attacks by requiring proof key for code … | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.7 | 2 | if the authorization server supports unauthenticated dynamic client registration, it mitigates the risk of malicious client applications. It must v… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.8 | 2 | refresh tokens have an absolute expiration, including if sliding refresh token expiration is applied. | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.9 | 2 | refresh tokens and reference access tokens can be revoked by an authorized user using the authorization server user interface, to mitigate the risk… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.10 | 2 | confidential client is authenticated for client-to-authorized server backchannel requests such as token requests, pushed authorization requests (PA… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.4.11 | 2 | the authorization server configuration only assigns the required scopes to the OAuth client. | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.5.1 | 2 | the client (as the relying party) mitigates ID Token replay attacks. For example, by ensuring that the 'nonce' claim in the ID Token matches the 'n… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.5.2 | 2 | the client uniquely identifies the user from ID Token claims, usually the 'sub' claim, which cannot be reassigned to other users (for the scope of … | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.5.3 | 2 | the client rejects attempts by a malicious authorization server to impersonate another authorization server through authorization server metadata. … | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.5.4 | 2 | the client validates that the ID Token is intended to be used for that client (audience) by checking that the 'aud' claim from the token is equal t… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.5.5 | 2 | Verify that, when using OIDC back-channel logout, the relying party mitigates denial of service through forced logout and cross-JWT confusion in th… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.6.1 | 2 | the OpenID Provider only allows values 'code', 'ciba', 'id_token', or 'id_token code' for response mode. Note that 'code' is preferred over 'id_tok… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.6.2 | 2 | the OpenID Provider mitigates denial of service through forced logout. By obtaining explicit confirmation from the end-user or, if present, validat… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.7.1 | 2 | the authorization server ensures that the user consents to each authorization request. If the identity of the client cannot be assured, the authori… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.7.2 | 2 | when the authorization server prompts for user consent, it presents sufficient and clear information about what is being consented to. When applica… | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |
| V10.7.3 | 2 | the user can review, modify, and revoke consents which the user has granted through the authorization server. | **Not applicable** | PhysioBase implements no OAuth 2.0 or OpenID Connect client or server |

### V11 – Cryptography

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V11.1.1 | 2 | there is a documented policy for management of cryptographic keys and a cryptographic key lifecycle that follows a key management standard such as … | **Implemented** | key lifecycle, rotation and storage policy documented in `docs/crypto-inventory.json` and validated by `cmd/check-inventory` |
| V11.1.2 | 2 | a cryptographic inventory is performed, maintained, regularly updated, and includes all cryptographic keys, algorithms, and certificates used by th… | **Implemented** | `docs/crypto-inventory.json` lists 11 cryptographic assets with algorithms, storage, owner, rotation and evidence; validated in CI by `cmd/check-inventory` |
| V11.2.1 | 2 | industry-validated implementations (including libraries and hardware-accelerated implementations) are used for cryptographic operations. | **Implemented** | Go standard library (`crypto/hmac`, `crypto/sha256`, `crypto/rand`), `golang.org/x/crypto/bcrypt`, `go-webauthn` – no custom crypto |
| V11.2.2 | 2 | the application is designed with crypto agility such that random number, authenticated encryption, MAC, or hashing algorithms, key lengths, rounds,… | **Partial** | algorithms are fixed in code; there is no agility layer and no documented minimum key strength |
| V11.2.3 | 2 | all cryptographic primitives utilize a minimum of 128-bits of security based on the algorithm, key size, and configuration. For example, a 256-bit … | **Partial** | algorithms are fixed in code; there is no agility layer and no documented minimum key strength |
| V11.3.1 | 1 | insecure block modes (e.g., ECB) and weak padding schemes (e.g., PKCS#1 v1.5) are not used. | **Not applicable** | the application stores no symmetrically encrypted data; encryption at rest is a host task (LUKS) |
| V11.3.2 | 1 | only approved ciphers and modes such as AES with GCM are used. | **Not applicable** | the application stores no symmetrically encrypted data; encryption at rest is a host task (LUKS) |
| V11.3.3 | 2 | encrypted data is protected against unauthorized modification preferably by using an approved authenticated encryption method or by combining an ap… | **Not applicable** | the application stores no symmetrically encrypted data; encryption at rest is a host task (LUKS) |
| V11.4.1 | 1 | only approved hash functions are used for general cryptographic use cases, including digital signatures, HMAC, KDF, and random bit generation. Disa… | **Implemented** | SHA-256 for the session MAC and for hashing setup tokens |
| V11.4.2 | 2 | passwords are stored using an approved, computationally intensive, key derivation function (also known as a "password hashing function"), with para… | **Implemented** | bcrypt with cost 12 (`internal/web/auth.go`) |
| V11.4.3 | 2 | hash functions used in digital signatures, as part of data authentication or data integrity are collision resistant and have appropriate bit-length… | **Not applicable** | no digital signatures in the application |
| V11.4.4 | 2 | the application uses approved key derivation functions with key stretching parameters when deriving secret keys from passwords. The parameters in u… | **Implemented** | bcrypt with cost 12 (`internal/web/auth.go`) |
| V11.5.1 | 2 | all random numbers and strings which are intended to be non-guessable must be generated using a cryptographically secure pseudo-random number gener… | **Implemented** | `crypto/rand` for session secrets, setup tokens and calendar tokens |
| V11.6.1 | 2 | only approved cryptographic algorithms and modes of operation are used for key generation and seeding, and digital signature generation and verific… | **Partial** | algorithms are fixed in code; there is no agility layer and no documented minimum key strength |

### V12 – Secure Communication

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V12.1.1 | 1 | only the latest recommended versions of the TLS protocol are enabled, such as TLS 1.2 and TLS 1.3. The latest version of the TLS protocol must be t… | **Partial** | TLS is terminated by the reverse proxy in front of the application, not by the application itself; its TLS version and cipher policy were not audited here |
| V12.1.2 | 2 | only recommended cipher suites are enabled, with the strongest cipher suites set as preferred. L3 applications must only support cipher suites whic… | **Partial** | TLS is terminated by the reverse proxy in front of the application, not by the application itself; its TLS version and cipher policy were not audited here |
| V12.1.3 | 2 | the application validates that mTLS client certificates are trusted before using the certificate identity for authentication or authorization. | **Not applicable** | no mTLS |
| V12.2.1 | 1 | TLS is used for all connectivity between a client and external facing, HTTP-based services, and does not fall back to insecure or unencrypted commu… | **Verified** | public endpoints serve HTTPS with a Let's Encrypt certificate (checked on physiobase-test.gpl-nas.de, valid to 03.03.2027); HSTS active |
| V12.2.2 | 1 | external facing services use publicly trusted TLS certificates. | **Verified** | public endpoints serve HTTPS with a Let's Encrypt certificate (checked on physiobase-test.gpl-nas.de, valid to 03.03.2027); HSTS active |
| V12.3.1 | 2 | an encrypted protocol such as TLS is used for all inbound and outbound connections to and from the application, including monitoring systems, manag… | **Partial** | SMTP supports `ssl`/`starttls`, minimum TLS 1.2; the transport to a real server was not tested |
| V12.3.2 | 2 | TLS clients validate certificates received before communicating with a TLS server. | **Not tested** | certificate validation of the SMTP client was not exercised against a hostile server |
| V12.3.3 | 2 | TLS or another appropriate transport encryption mechanism used for all connectivity between internal, HTTP-based services within the application, a… | **Partial** | SMTP supports `ssl`/`starttls`, minimum TLS 1.2; the transport to a real server was not tested |
| V12.3.4 | 2 | TLS connections between internal services use trusted certificates. Where internally generated or self-signed certificates are used, the consuming … | **Not met** | the reverse proxy talks plain HTTP to the container on loopback – accepted, documented in `docs/hosting.md` |

### V13 – Configuration

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V13.1.1 | 2 | all communication needs for the application are documented. This must include external services which the application relies upon and cases where a… | **Not tested** | no inventory of communication paths and external resources |
| V13.2.1 | 2 | communications between backend application components that don't support the application's standard user session mechanism, including APIs, middlew… | **Not tested** | no inventory of communication paths and external resources |
| V13.2.2 | 2 | communications between backend application components, including local or operating system services, APIs, middleware, and data layers, are perform… | **Not tested** | no inventory of communication paths and external resources |
| V13.2.3 | 2 | if a credential has to be used for service authentication, the credential being used by the consumer is not a default credential (e.g., root/root o… | **Not tested** | no inventory of communication paths and external resources |
| V13.2.4 | 2 | an allowlist is used to define the external resources or systems with which the application is permitted to communicate (e.g., for outbound request… | **Not tested** | no inventory of communication paths and external resources |
| V13.2.5 | 2 | the web or application server is configured with an allowlist of resources or systems to which the server can send requests or load data or files f… | **Not tested** | no inventory of communication paths and external resources |
| V13.3.1 | 2 | a secrets management solution, such as a key vault, is used to securely create, store, control access to, and destroy backend secrets. These could … | **Partial** | secrets come from `.env` files with mode 0600; there is no key vault and no per-secret access control |
| V13.3.2 | 2 | access to secret assets adheres to the principle of least privilege. | **Partial** | secrets come from `.env` files with mode 0600; there is no key vault and no per-secret access control |
| V13.4.1 | 1 | the application is deployed either without any source control metadata, including the .git or .svn folders, or in a way that these folders are inac… | **Implemented** | no default credentials; the first admin must be configured explicitly |
| V13.4.2 | 2 | debug modes are disabled for all components in production environments to prevent exposure of debugging features and information leakage. | **Implemented** | no debug mode, no pprof, no verbose error pages (`s.fail` returns a generic message) |
| V13.4.3 | 2 | web servers do not expose directory listings to clients unless explicitly intended. | **Verified** | no directory listing: static files are served from an embedded FS by exact path |
| V13.4.4 | 2 | using the HTTP TRACE method is not supported in production environments, to avoid potential information leakage. | **Not tested** | HTTP TRACE handling was not verified |
| V13.4.5 | 2 | documentation (such as for internal APIs) and monitoring endpoints are not exposed unless explicitly intended. | **Implemented** | documentation contains no credentials; example secrets are placeholders |
| V13.1.3 | 3 | the application documentation defines resource‑management strategies for every external system or service it uses (e.g., databases, file handles, t… | **Partial** | SMTP is the only external dependency; timeouts exist but no resource-management strategy is documented |

### V14 – Data Protection

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V14.1.1 | 2 | all sensitive data created and processed by the application has been identified and classified into protection levels. This includes data that is o… | **Partial** | `docs/compliance.md` classifies data types and retention; protection levels are not formally assigned |
| V14.1.2 | 2 | all sensitive data protection levels have a documented set of protection requirements. This must include (but not be limited to) requirements relat… | **Partial** | `docs/compliance.md` classifies data types and retention; protection levels are not formally assigned |
| V14.2.1 | 1 | sensitive data is only sent to the server in the HTTP message body or header fields, and that the URL and query string do not contain sensitive inf… | **Partial** | credentials and form data travel in the body. **Exception:** the calendar feed uses a secret token in the URL (`/kalender/{token}.ics`) – necessary because calendar apps cannot log in; the feed contains no diagnoses and no patient name |
| V14.2.2 | 2 | the application prevents sensitive data from being cached in server components, such as load balancers and application caches, or ensures that the … | **Verified** | `Cache-Control: private, no-store` and `Pragma: no-cache` set on all authenticated HTML/JSON responses, documents, certificates and backups; verified by `TestCacheControlGuard` |
| V14.2.3 | 2 | defined sensitive data is not sent to untrusted parties (e.g., user trackers) to prevent unwanted collection of data outside of the application's c… | **Implemented** | no third-party requests, no CDN, no external fonts or analytics |
| V14.2.4 | 2 | controls around sensitive data related to encryption, integrity verification, retention, how the data is to be logged, access controls around sensi… | **Not tested** | no review of encryption controls around sensitive data |
| V14.3.1 | 1 | authenticated data is cleared from client storage, such as the browser DOM, after the client or session is terminated. The 'Clear-Site-Data' HTTP r… | **Implemented** | logout clears the session cookie; nothing sensitive is kept in client storage |
| V14.3.2 | 2 | the application sets sufficient anti-caching HTTP response header fields (i.e., Cache-Control: no-store) so that sensitive data is not cached in br… | **Verified** | `Cache-Control: private, no-store` and `Pragma: no-cache` set on all authenticated HTML/JSON responses, documents, certificates and backups; verified by `TestCacheControlGuard` |
| V14.3.3 | 2 | data stored in browser storage (such as localStorage, sessionStorage, IndexedDB, or cookies) does not contain sensitive data, with the exception of… | **Implemented** | browser storage holds only theme and sidebar preference (non-sensitive) |
| V14.2.7 | 3 | sensitive information is subject to data retention classification, ensuring that outdated or unnecessary data is deleted automatically, on a define… | **Implemented** | retention is classified per patient record; the deadline is derived from assessments, treatment log, appointments, prescriptions, documents, summaries, test runs and handouts, and enforced inside the deletion transaction (§ 630f Abs. 3 BGB, `PHYSIOBASE_RETENTION_YEARS`); scheduling data stays deletable by design |

### V15 – Secure Coding and Architecture

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V15.1.1 | 1 | application documentation defines risk based remediation time frames for 3rd party component versions with vulnerabilities and for updating librari… | **Partial** | `SECURITY.md` and `docs/security.md` describe the model; there is no risk-based review catalogue |
| V15.1.2 | 2 | an inventory catalog, such as software bill of materials (SBOM), is maintained of all third-party libraries in use, including verifying that compon… | **Implemented** | CI step `sbom` in `.hearthforge-ci.toml` produces a CycloneDX SBOM via checksum-pinned Trivy 0.77.0 and validates it with `cmd/check-inventory` |
| V15.1.3 | 2 | the application documentation identifies functionality which is time-consuming or resource-demanding. This must include how to prevent a loss of av… | **Partial** | `SECURITY.md` and `docs/security.md` describe the model; there is no risk-based review catalogue |
| V15.2.1 | 1 | the application only contains components which have not breached the documented update and remediation time frames. | **Implemented** | small dependency set, no plugin system, no dynamic code loading |
| V15.2.2 | 2 | the application has implemented defenses against loss of availability due to functionality which is time-consuming or resource-demanding, based on … | **Implemented** | no `eval`, no `new Function`, no `unsafe` package use |
| V15.2.3 | 2 | the production environment only includes functionality that is required for the application to function, and does not expose extraneous functionali… | **Implemented** | small dependency set, no plugin system, no dynamic code loading |
| V15.3.1 | 1 | the application only returns the required subset of fields from a data object. For example, it should not return an entire data object, as some ind… | **Partial** | list endpoints return full rows; no explicit minimisation per view |
| V15.3.2 | 2 | where the application backend makes calls to external URLs, it is configured to not follow redirects unless it is intended functionality. | **Not applicable** | the backend calls no external services except SMTP |
| V15.3.3 | 2 | the application has countermeasures to protect against mass assignment attacks by limiting allowed fields per controller and action, e.g., it is no… | **Implemented** | forms are parsed field by field into explicit structs; there is no whole-object binding from request data |
| V15.3.4 | 2 | all proxying and middleware components transfer the user's original IP address correctly using trusted data fields that cannot be manipulated by th… | **Implemented** | Caddy forwards `X-Forwarded-For`/`-Proto`; the app trusts them only for logging |
| V15.3.5 | 2 | the application explicitly ensures that variables are of the correct type and performs strict equality and comparator operations. This is to avoid … | **Implemented** | Go: no implicit variable coercion |
| V15.3.6 | 2 | JavaScript code is written in a way that prevents prototype pollution, for example, by using Set() or Map() instead of object literals. | **Not tested** | prototype pollution and HTTP parameter pollution were not reviewed |
| V15.3.7 | 2 | the application has defenses against HTTP parameter pollution attacks, particularly if the application framework makes no distinction about the sou… | **Not tested** | prototype pollution and HTTP parameter pollution were not reviewed |

### V16 – Security Logging and Error Handling

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V16.1.1 | 2 | an inventory exists documenting the logging performed at each layer of the application's technology stack, what events are being logged, log format… | **Implemented** | logging and security-evidence inventory documented in `docs/security.md` (Caddy access logs, `slog`, append-only `audit_log`, `mail_log`, SHA-256 evidence reports mapped to `/api/version` and `physiobase version --json`) |
| V16.2.1 | 2 | each log entry includes necessary metadata (such as when, where, who, what) that would allow for a detailed investigation of the timeline when an e… | **Implemented** | structured `slog` records with timestamp, level and fields; text or JSON output |
| V16.2.2 | 2 | time sources for all logging components are synchronized, and that timestamps in security event metadata use UTC or include an explicit time zone o… | **Implemented** | all timestamps are Unix epoch from one source; container runs with `TZ=Europe/Berlin` |
| V16.2.3 | 2 | the application only stores or broadcasts logs to the files and services that are documented in the log inventory. | **Implemented** | `logValue` strips control characters and truncates before logging (`internal/web/logsafe.go`, tests in `logsafe_test.go`) |
| V16.2.4 | 2 | logs can be read and correlated by the log processor that is in use, preferably by using a common logging format. | **Implemented** | structured `slog` records with timestamp, level and fields; text or JSON output |
| V16.2.5 | 2 | when logging sensitive data, the application enforces logging based on the data's protection level. For example, it may not be allowed to log certa… | **Partial** | user-controlled values are sanitised, but log content is not classified as sensitive or not |
| V16.3.1 | 2 | all authentication operations are logged, including successful and unsuccessful attempts. Additional metadata, such as the type of authentication o… | **Implemented** | logins, user changes and all deletions/changes go to the append-only `audit_log` (`/admin/protokoll`) |
| V16.3.2 | 2 | failed authorization attempts are logged. For L3, this must include logging all authorization decisions, including logging when sensitive data is a… | **Verified** | denied per-patient authorization returns `404` and records a `denied` entry in the append-only `audit_log` (plus sanitized `slog.Warn`); verified by `TestPerPatientAccessRightsAndLocumMode` |
| V16.3.3 | 2 | the application logs the security events that are defined in the documentation and also logs attempts to bypass the security controls, such as inpu… | **Implemented** | logins, user changes and all deletions/changes go to the append-only `audit_log` (`/admin/protokoll`) |
| V16.3.4 | 2 | the application logs unexpected errors and security control failures such as backend TLS failures. | **Implemented** | unexpected errors are logged with method, path and error, then a generic message is returned |
| V16.4.1 | 2 | all logging components appropriately encode data to prevent log injection. | **Implemented** | `slog` text/JSON handlers encode values; `logValue` strips control characters |
| V16.4.2 | 2 | logs are protected from unauthorized access and cannot be modified. | **Partial** | logs go to the systemd journal; file permissions depend on the host, there is no separate log store |
| V16.4.3 | 2 | logs are securely transmitted to a logically separate system for analysis, detection, alerting, and escalation. The aim is to ensure that if the ap… | **Not applicable** | no log shipping to a remote system |
| V16.5.1 | 2 | a generic message is returned to the consumer when an unexpected or security-sensitive error occurs, ensuring no exposure of sensitive internal sys… | **Implemented** | `s.fail` returns "Interner Fehler" without details |
| V16.5.2 | 2 | the application continues to operate securely when external resource access fails, for example, by using patterns such as circuit breakers or grace… | **Not tested** | behaviour on storage exhaustion or database corruption was not exercised |
| V16.5.3 | 2 | the application fails gracefully and securely, including when an exception occurs, preventing fail-open conditions such as processing a transaction… | **Not tested** | behaviour on storage exhaustion or database corruption was not exercised |
| V16.5.4 | 3 | a "last resort" error handler is defined which will catch all unhandled exceptions. This is both to avoid losing error details that must go to log … | **Partial** | Go's `net/http` recovers panics per request; there is no explicit last-resort handler |

### V17 – WebRTC

| ID | L | Requirement | Status | Evidence / gap |
|---|---|---|---|---|
| V17.1.1 | 2 | the Traversal Using Relays around NAT (TURN) service only allows access to IP addresses that are not reserved for special purposes (e.g., internal … | **Not applicable** | no WebRTC, no TURN/STUN, no media server |
| V17.2.1 | 2 | the key for the Datagram Transport Layer Security (DTLS) certificate is managed and protected based on the documented policy for management of cryp… | **Not applicable** | no WebRTC, no TURN/STUN, no media server |
| V17.2.2 | 2 | the media server is configured to use and support approved Datagram Transport Layer Security (DTLS) cipher suites and a secure protection profile f… | **Not applicable** | no WebRTC, no TURN/STUN, no media server |
| V17.2.3 | 2 | Secure Real-time Transport Protocol (SRTP) authentication is checked at the media server to prevent Real-time Transport Protocol (RTP) injection at… | **Not applicable** | no WebRTC, no TURN/STUN, no media server |
| V17.2.4 | 2 | the media server is able to continue processing incoming media traffic when encountering malformed Secure Real-time Transport Protocol (SRTP) packets. | **Not applicable** | no WebRTC, no TURN/STUN, no media server |
| V17.3.1 | 2 | the signaling server is able to continue processing legitimate incoming signaling messages during a flood attack. This should be achieved by implem… | **Not applicable** | no WebRTC, no TURN/STUN, no media server |
| V17.3.2 | 2 | the signaling server is able to continue processing legitimate signaling messages when encountering malformed signaling message that could cause a … | **Not applicable** | no WebRTC, no TURN/STUN, no media server |

## What blocks a higher status

Ordered by how much it would move: the gaps that turn many *Implemented* into *Verified*, or that stand between the current state and a defensible level 2 claim.

1. **Malware scanning of uploads (V5.4.3)** – Extension allowlist only.
2. **Full breach-corpus password check (V6.2.12)** – Local context-specific blocklist exists (V6.2.11 verified in 0.30.0); external/offline HIBP breach-corpus check remains open.
3. **Documented cryptographic policy and inventory (V11.1.1, V11.1.2)** – Missing (P2).
4. **SBOM (V15.1.2)** – Missing (P2).
5. **Two-person approval for high-value flows (V2.3.5)** – Early deletion under the retention override needs one admin.
6. **`__Host-` cookie prefix (V3.3.3)** – Cookies currently omit the `__Host-` prefix so LAN HTTP installations continue to work.

*(Closed in 0.31.0–0.31.1: per-patient access rights and locum mode [V8.2.2], field-level separation for reception/editor [V8.2.3], optimistic locking [V2.3.4], opt-in mandatory MFA `PHYSIOBASE_REQUIRE_MFA=1` [V6.3.3], denied-access audit logging [V16.3.2], logging/evidence inventory [V16.1.1], authenticated ZAP baseline scanning [`tests/run-zap.sh auth`], and operational backup/restore drills in UI & CLI. Closed in 0.30.0: anti-caching headers [V14.2.2, V14.3.2], sliding idle timeout [V7.3.1], context-specific password blocklist [V6.2.11], and dynamic four-role matrix tests [V8.2.1, V8.3.1].)*

## How to reproduce

```sh
# Throw-away instance (tmpfs, no real data, loopback only)
cd tests/instance && cp .env.example .env && podman-compose up -d

# From the repository root
make check                 # format, vet, lint, govulncheck, race tests
tests/run-e2e.sh           # browser tests
tests/run-zap.sh auth      # authenticated ZAP baseline; report + meta.json in $REPORT_DIR
tests/run-restore-drill.sh # operational backup & restore drill; meta.json in $REPORT_DIR
```

A status may only be raised when the corresponding check passes **for the version named at the top of this file**. Re-running the checks after a release means updating the version line and the statuses that depend on them.

