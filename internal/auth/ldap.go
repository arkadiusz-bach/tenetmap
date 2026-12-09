package auth

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"
)

// LDAPIdentity is the verified user profile returned after an LDAP bind.
type LDAPIdentity struct {
	DN       string
	Username string
	Email    string
	Name     string
	Groups   []string
	Role     Role
}

// AuthenticateLDAP authenticates username + password against an LDAP v3 server (ldap://, ldaps://, or StartTLS).
func AuthenticateLDAP(ctx context.Context, cfg LDAPConfig, username, password string) (*LDAPIdentity, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, errors.New("username and password are required")
	}
	if cfg.URL == "" {
		return nil, errors.New("LDAP URL is not configured")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	conn, err := dialLDAP(ctx, cfg, timeout)
	if err != nil {
		return nil, fmt.Errorf("LDAP connection failed: %w", err)
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(timeout))
	}

	client := &ldapConn{conn: conn}

	// Upgrade via StartTLS when configured on ldap://
	if cfg.StartTLS && !strings.HasPrefix(strings.ToLower(cfg.URL), "ldaps://") {
		if err := client.startTLS(cfg); err != nil {
			return nil, fmt.Errorf("LDAP StartTLS failed: %w", err)
		}
	}

	var userDN string
	var attrs map[string][]string

	if cfg.UserDNTemplate != "" && cfg.BindDN == "" {
		// Direct bind mode (e.g. uid=%s,ou=users,dc=example,dc=com)
		userDN = fmt.Sprintf(cfg.UserDNTemplate, escapeLDAPDN(username))
		if err := client.simpleBind(userDN, password); err != nil {
			return nil, errors.New("invalid LDAP credentials")
		}
		// Try reading user's own entry after binding.
		if entries, err := client.search(userDN, 0, "(objectClass=*)", []string{
			cfg.AttrUsername, cfg.AttrEmail, cfg.AttrDisplayName, cfg.AttrGroups, "cn", "mail", "uid", "displayName", "memberOf",
		}); err == nil && len(entries) > 0 {
			attrs = entries[0].attrs
		}
	} else {
		// Service account bind (or anonymous bind if BindDN is empty) -> Search user DN -> Bind as user
		if cfg.BindDN != "" {
			if err := client.simpleBind(cfg.BindDN, cfg.BindPassword); err != nil {
				return nil, fmt.Errorf("LDAP service bind failed: %w", err)
			}
		}
		if cfg.BaseDN == "" {
			return nil, errors.New("LDAP base DN is not configured")
		}
		filter := expandLDAPFilter(cfg.UserFilter, username)
		reqAttrs := []string{cfg.AttrUsername, cfg.AttrEmail, cfg.AttrDisplayName, cfg.AttrGroups, "cn", "mail", "uid", "displayName", "memberOf"}
		entries, err := client.search(cfg.BaseDN, 2, filter, reqAttrs)
		if err != nil {
			return nil, fmt.Errorf("LDAP search failed: %w", err)
		}
		if len(entries) == 0 {
			return nil, errors.New("invalid LDAP credentials")
		}
		if len(entries) > 1 {
			return nil, errors.New("multiple LDAP entries matched user")
		}
		userDN = entries[0].dn
		attrs = entries[0].attrs

		// Re-bind as the found user to verify their password.
		if err := client.simpleBind(userDN, password); err != nil {
			return nil, errors.New("invalid LDAP credentials")
		}
	}

	email := firstAttr(attrs, cfg.AttrEmail, "mail")
	if email == "" && strings.Contains(username, "@") {
		email = username
	}
	if email == "" {
		email = strings.ToLower(username) + "@ldap.local"
	}
	email = strings.ToLower(strings.TrimSpace(email))

	displayName := firstAttr(attrs, cfg.AttrDisplayName, "displayName", "cn", cfg.AttrUsername, "uid")
	if displayName == "" {
		displayName = username
	}

	groups := allAttrs(attrs, cfg.AttrGroups, "memberOf")
	// Optional secondary group search (for posixGroup / groupOfNames servers without memberOf).
	if cfg.GroupBaseDN != "" && cfg.GroupFilter != "" {
		gFilter := expandLDAPFilter(cfg.GroupFilter, userDN)
		if gEntries, err := client.search(cfg.GroupBaseDN, 2, gFilter, []string{"cn"}); err == nil {
			for _, ge := range gEntries {
				groups = append(groups, ge.dn)
				if cn := firstAttr(ge.attrs, "cn"); cn != "" {
					groups = append(groups, cn)
				}
			}
		}
	}

	role := mapLDAPRole(cfg, groups)
	return &LDAPIdentity{
		DN:       userDN,
		Username: username,
		Email:    email,
		Name:     displayName,
		Groups:   groups,
		Role:     role,
	}, nil
}

func mapLDAPRole(cfg LDAPConfig, groups []string) Role {
	has := func(target string) bool {
		target = strings.ToLower(strings.TrimSpace(target))
		if target == "" {
			return false
		}
		for _, g := range groups {
			gl := strings.ToLower(strings.TrimSpace(g))
			if gl == target || strings.HasPrefix(gl, "cn="+target+",") {
				return true
			}
		}
		return false
	}
	if has(cfg.SuperAdminGroup) {
		return RoleSuperAdmin
	}
	if has(cfg.AdminGroup) {
		return RoleAdmin
	}
	if has(cfg.WriteGroup) {
		return RoleWrite
	}
	if ValidRole(cfg.DefaultRole) {
		return cfg.DefaultRole
	}
	return RoleRead
}

func firstAttr(attrs map[string][]string, names ...string) string {
	for _, n := range names {
		if n == "" {
			continue
		}
		for k, vals := range attrs {
			if strings.EqualFold(k, n) && len(vals) > 0 && strings.TrimSpace(vals[0]) != "" {
				return strings.TrimSpace(vals[0])
			}
		}
	}
	return ""
}

func allAttrs(attrs map[string][]string, names ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		if n == "" {
			continue
		}
		for k, vals := range attrs {
			if strings.EqualFold(k, n) {
				for _, v := range vals {
					if !seen[v] {
						seen[v] = true
						out = append(out, v)
					}
				}
			}
		}
	}
	return out
}

// EscapeLDAPFilter escapes special characters according to RFC 4515 to prevent LDAP injection.
func EscapeLDAPFilter(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\5c`)
		case '*':
			b.WriteString(`\2a`)
		case '(':
			b.WriteString(`\28`)
		case ')':
			b.WriteString(`\29`)
		case 0:
			b.WriteString(`\00`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func escapeLDAPDN(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ',', '+', '"', '\\', '<', '>', ';', '#', '=':
			b.WriteByte('\\')
			b.WriteByte(s[i])
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func expandLDAPFilter(tmpl, value string) string {
	escaped := EscapeLDAPFilter(value)
	return strings.ReplaceAll(tmpl, "%s", escaped)
}

func dialLDAP(ctx context.Context, cfg LDAPConfig, timeout time.Duration) (net.Conn, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil {
		return nil, err
	}
	scheme := strings.ToLower(u.Scheme)
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if scheme == "ldaps" {
			port = "636"
		} else {
			port = "389"
		}
	}
	addr := net.JoinHostPort(host, port)
	dialer := &net.Dialer{Timeout: timeout}
	if scheme == "ldaps" {
		tlsCfg := &tls.Config{
			ServerName:         host,
			InsecureSkipVerify: cfg.InsecureSkipVerify,
			MinVersion:         tls.VersionTLS12,
		}
		return tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	}
	return dialer.DialContext(ctx, "tcp", addr)
}

// --- Minimal RFC 4511 LDAP v3 ASN.1 BER Client ----------------------------------------------------------------------

type ldapConn struct {
	conn  net.Conn
	msgID int
}

type ldapEntry struct {
	dn    string
	attrs map[string][]string
}

func (c *ldapConn) nextID() int {
	c.msgID++
	return c.msgID
}

func (c *ldapConn) startTLS(cfg LDAPConfig) error {
	id := c.nextID()
	// ExtendedRequest [APPLICATION 23] ::= SEQUENCE { requestName [0] LDAPOID }
	oid := []byte("1.3.6.1.4.1.1466.20037")
	extReq := berWrap(0x77, berWrap(0x80, oid))
	msg := berSequence(berInt(id), extReq)
	if _, err := c.conn.Write(msg); err != nil {
		return err
	}
	resp, err := c.readMessage()
	if err != nil {
		return err
	}
	code, diag, err := parseLDAPResult(resp, 0x78) // ExtendedResponse [APPLICATION 24]
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("StartTLS refused (code %d): %s", code, diag)
	}
	u, _ := url.Parse(cfg.URL)
	tlsConn := tls.Client(c.conn, &tls.Config{
		ServerName:         u.Hostname(),
		InsecureSkipVerify: cfg.InsecureSkipVerify,
		MinVersion:         tls.VersionTLS12,
	})
	if err := tlsConn.Handshake(); err != nil {
		return err
	}
	c.conn = tlsConn
	return nil
}

func (c *ldapConn) simpleBind(dn, password string) error {
	id := c.nextID()
	// BindRequest [APPLICATION 0] ::= SEQUENCE { version INTEGER (3), name LDAPDN, authentication [0] simple }
	bindBody := concatBytes(
		berInt(3),
		berOctetString([]byte(dn)),
		berWrap(0x80, []byte(password)),
	)
	msg := berSequence(berInt(id), berWrap(0x60, bindBody))
	if _, err := c.conn.Write(msg); err != nil {
		return err
	}
	resp, err := c.readMessage()
	if err != nil {
		return err
	}
	code, diag, err := parseLDAPResult(resp, 0x61) // BindResponse [APPLICATION 1]
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("bind failed (code %d): %s", code, diag)
	}
	return nil
}

func (c *ldapConn) search(baseDN string, scope int, filter string, attrs []string) ([]ldapEntry, error) {
	id := c.nextID()
	filterBER, err := encodeLDAPFilter(filter)
	if err != nil {
		return nil, err
	}
	var attrSeq bytes.Buffer
	for _, a := range attrs {
		if a != "" {
			attrSeq.Write(berOctetString([]byte(a)))
		}
	}
	searchBody := concatBytes(
		berOctetString([]byte(baseDN)),
		berEnum(scope), // 0=baseObject, 1=singleLevel, 2=wholeSubtree
		berEnum(0),     // derefAliases = neverDerefAliases
		berInt(10),     // sizeLimit
		berInt(10),     // timeLimit
		berBool(false), // typesOnly
		filterBER,
		berWrap(0x30, attrSeq.Bytes()),
	)
	msg := berSequence(berInt(id), berWrap(0x63, searchBody)) // SearchRequest [APPLICATION 3]
	if _, err := c.conn.Write(msg); err != nil {
		return nil, err
	}
	var entries []ldapEntry
	for {
		resp, err := c.readMessage()
		if err != nil {
			return nil, err
		}
		_, opTag, opBody, err := unwrapLDAPMessage(resp)
		if err != nil {
			return nil, err
		}
		switch opTag {
		case 0x64: // SearchResultEntry [APPLICATION 4]
			e, err := parseSearchEntry(opBody)
			if err != nil {
				return nil, err
			}
			entries = append(entries, e)
		case 0x73: // SearchResultReference [APPLICATION 19] -> ignore
			continue
		case 0x65: // SearchResultDone [APPLICATION 5]
			code, diag, err := parseResultBody(opBody)
			if err != nil {
				return nil, err
			}
			if code != 0 && code != 4 { // 4 = sizeLimitExceeded
				return nil, fmt.Errorf("search failed (code %d): %s", code, diag)
			}
			return entries, nil
		default:
			return nil, fmt.Errorf("unexpected LDAP response tag 0x%02x", opTag)
		}
	}
}

func (c *ldapConn) readMessage() ([]byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(c.conn, hdr[:]); err != nil {
		return nil, err
	}
	if hdr[0] != 0x30 {
		return nil, fmt.Errorf("expected BER SEQUENCE 0x30, got 0x%02x", hdr[0])
	}
	length, extraLen, err := readBERLength(c.conn, hdr[1])
	if err != nil {
		return nil, err
	}
	if length > 4<<20 {
		return nil, errors.New("LDAP message too large")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(c.conn, body); err != nil {
		return nil, err
	}
	out := make([]byte, 0, 2+len(extraLen)+length)
	out = append(out, hdr[0], hdr[1])
	out = append(out, extraLen...)
	out = append(out, body...)
	return out, nil
}

func readBERLength(r io.Reader, first byte) (int, []byte, error) {
	if first&0x80 == 0 {
		return int(first), nil, nil
	}
	numBytes := int(first & 0x7f)
	if numBytes == 0 || numBytes > 4 {
		return 0, nil, errors.New("unsupported BER length encoding")
	}
	buf := make([]byte, numBytes)
	if _, err := io.ReadFull(r, buf); err != nil {
		return 0, nil, err
	}
	length := 0
	for _, b := range buf {
		length = (length << 8) | int(b)
	}
	return length, buf, nil
}

func berLength(n int) []byte {
	if n < 128 {
		return []byte{byte(n)}
	}
	var tmp [4]byte
	i := 4
	for v := n; v > 0; v >>= 8 {
		i--
		tmp[i] = byte(v & 0xff)
	}
	count := 4 - i
	out := make([]byte, 1+count)
	out[0] = byte(0x80 | count)
	copy(out[1:], tmp[i:])
	return out
}

func berWrap(tag byte, content []byte) []byte {
	lenBytes := berLength(len(content))
	out := make([]byte, 0, 1+len(lenBytes)+len(content))
	out = append(out, tag)
	out = append(out, lenBytes...)
	out = append(out, content...)
	return out
}

func berSequence(items ...[]byte) []byte {
	return berWrap(0x30, concatBytes(items...))
}

func berOctetString(b []byte) []byte { return berWrap(0x04, b) }
func berBool(v bool) []byte {
	if v {
		return berWrap(0x01, []byte{0xff})
	}
	return berWrap(0x01, []byte{0x00})
}

func berIntBytes(v int) []byte {
	if v == 0 {
		return []byte{0}
	}
	var tmp [8]byte
	i := 8
	for n := v; n > 0; n >>= 8 {
		i--
		tmp[i] = byte(n & 0xff)
	}
	if tmp[i]&0x80 != 0 {
		i--
		tmp[i] = 0
	}
	return tmp[i:]
}

func berInt(v int) []byte  { return berWrap(0x02, berIntBytes(v)) }
func berEnum(v int) []byte { return berWrap(0x0a, berIntBytes(v)) }

func concatBytes(parts ...[]byte) []byte {
	total := 0
	for _, p := range parts {
		total += len(p)
	}
	out := make([]byte, 0, total)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func berReadElement(data []byte) (tag byte, content []byte, rest []byte, err error) {
	if len(data) < 2 {
		return 0, nil, nil, errors.New("truncated BER element")
	}
	tag = data[0]
	idx := 2
	var length int
	if data[1]&0x80 == 0 {
		length = int(data[1])
	} else {
		n := int(data[1] & 0x7f)
		if n == 0 || n > 4 || len(data) < 2+n {
			return 0, nil, nil, errors.New("invalid BER length")
		}
		for i := 0; i < n; i++ {
			length = (length << 8) | int(data[2+i])
		}
		idx = 2 + n
	}
	if len(data) < idx+length {
		return 0, nil, nil, errors.New("truncated BER body")
	}
	return tag, data[idx : idx+length], data[idx+length:], nil
}

func unwrapLDAPMessage(raw []byte) (int, byte, []byte, error) {
	tag, body, _, err := berReadElement(raw)
	if err != nil || tag != 0x30 {
		return 0, 0, nil, errors.New("invalid LDAP message envelope")
	}
	idTag, idBytes, rest, err := berReadElement(body)
	if err != nil || idTag != 0x02 {
		return 0, 0, nil, errors.New("missing LDAP messageID")
	}
	msgID := 0
	for _, b := range idBytes {
		msgID = (msgID << 8) | int(b)
	}
	opTag, opBody, _, err := berReadElement(rest)
	if err != nil {
		return 0, 0, nil, errors.New("missing LDAP protocolOp")
	}
	return msgID, opTag, opBody, nil
}

func parseLDAPResult(raw []byte, expectedTag byte) (int, string, error) {
	_, opTag, opBody, err := unwrapLDAPMessage(raw)
	if err != nil {
		return -1, "", err
	}
	if opTag != expectedTag {
		return -1, "", fmt.Errorf("unexpected LDAP tag 0x%02x (expected 0x%02x)", opTag, expectedTag)
	}
	return parseResultBody(opBody)
}

func parseResultBody(body []byte) (int, string, error) {
	codeTag, codeBytes, rest, err := berReadElement(body)
	if err != nil || codeTag != 0x0a {
		return -1, "", errors.New("invalid LDAP resultCode")
	}
	code := 0
	for _, b := range codeBytes {
		code = (code << 8) | int(b)
	}
	_, _, rest, err = berReadElement(rest) // matchedDN
	if err != nil {
		return code, "", nil
	}
	_, diagBytes, _, err := berReadElement(rest) // diagnosticMessage
	if err != nil {
		return code, "", nil
	}
	return code, string(diagBytes), nil
}

func parseSearchEntry(body []byte) (ldapEntry, error) {
	tag, dnBytes, rest, err := berReadElement(body)
	if err != nil || tag != 0x04 {
		return ldapEntry{}, errors.New("invalid SearchResultEntry DN")
	}
	entry := ldapEntry{dn: string(dnBytes), attrs: map[string][]string{}}
	tag, attrList, _, err := berReadElement(rest)
	if err != nil || tag != 0x30 {
		return entry, nil
	}
	for len(attrList) > 0 {
		aTag, aBody, next, err := berReadElement(attrList)
		if err != nil || aTag != 0x30 {
			break
		}
		attrList = next
		tTag, typeBytes, valsRest, err := berReadElement(aBody)
		if err != nil || tTag != 0x04 {
			continue
		}
		attrName := string(typeBytes)
		vTag, valSet, _, err := berReadElement(valsRest)
		if err != nil || vTag != 0x31 {
			continue
		}
		for len(valSet) > 0 {
			_, vBytes, vNext, err := berReadElement(valSet)
			if err != nil {
				break
			}
			valSet = vNext
			entry.attrs[attrName] = append(entry.attrs[attrName], string(vBytes))
		}
	}
	return entry, nil
}

// --- RFC 4515 LDAP Filter Parser & BER Encoder ----------------------------------------------------------------------

func encodeLDAPFilter(filter string) ([]byte, error) {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return berWrap(0x87, []byte("objectClass")), nil
	}
	ber, rest, err := parseFilter(filter)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(rest) != "" {
		return nil, fmt.Errorf("trailing characters in LDAP filter: %q", rest)
	}
	return ber, nil
}

func parseFilter(s string) ([]byte, string, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "(") {
		return nil, "", fmt.Errorf("LDAP filter must start with '(': %q", s)
	}
	s = s[1:]
	if len(s) == 0 {
		return nil, "", errors.New("unexpected end of LDAP filter")
	}
	switch s[0] {
	case '&', '|':
		op := s[0]
		rest := s[1:]
		var children bytes.Buffer
		count := 0
		for {
			rest = strings.TrimSpace(rest)
			if strings.HasPrefix(rest, ")") {
				rest = rest[1:]
				break
			}
			child, next, err := parseFilter(rest)
			if err != nil {
				return nil, "", err
			}
			children.Write(child)
			rest = next
			count++
		}
		if count == 0 {
			return nil, "", errors.New("empty compound LDAP filter")
		}
		tag := byte(0xa0) // AND
		if op == '|' {
			tag = 0xa1 // OR
		}
		return berWrap(tag, children.Bytes()), rest, nil
	case '!':
		child, rest, err := parseFilter(s[1:])
		if err != nil {
			return nil, "", err
		}
		rest = strings.TrimSpace(rest)
		if !strings.HasPrefix(rest, ")") {
			return nil, "", errors.New("unclosed NOT filter")
		}
		return berWrap(0xa2, child), rest[1:], nil
	default:
		closeIdx := strings.IndexByte(s, ')')
		if closeIdx < 0 {
			return nil, "", errors.New("unclosed LDAP filter item")
		}
		item := s[:closeIdx]
		rest := s[closeIdx+1:]
		eqIdx := strings.IndexByte(item, '=')
		if eqIdx <= 0 {
			return nil, "", fmt.Errorf("invalid LDAP filter item: %q", item)
		}
		attr := strings.TrimSpace(item[:eqIdx])
		val := item[eqIdx+1:]
		if val == "*" {
			// present [7] AttributeDescription
			return berWrap(0x87, []byte(attr)), rest, nil
		}
		if strings.Contains(val, "*") {
			// substrings [4] SubstringFilter
			parts := strings.Split(val, "*")
			var subs bytes.Buffer
			for i, p := range parts {
				if p == "" {
					continue
				}
				decoded := unescapeLDAPFilterValue(p)
				switch {
				case i == 0:
					subs.Write(berWrap(0x80, decoded))
				case i == len(parts)-1:
					subs.Write(berWrap(0x82, decoded))
				default:
					subs.Write(berWrap(0x81, decoded))
				}
			}
			body := concatBytes(berOctetString([]byte(attr)), berWrap(0x30, subs.Bytes()))
			return berWrap(0xa4, body), rest, nil
		}
		// equalityMatch [3] AttributeValueAssertion
		body := concatBytes(berOctetString([]byte(attr)), berOctetString(unescapeLDAPFilterValue(val)))
		return berWrap(0xa3, body), rest, nil
	}
}

func unescapeLDAPFilterValue(s string) []byte {
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+2 < len(s) {
			hi, ok1 := hexNibble(s[i+1])
			lo, ok2 := hexNibble(s[i+2])
			if ok1 && ok2 {
				out = append(out, (hi<<4)|lo)
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return out
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}
