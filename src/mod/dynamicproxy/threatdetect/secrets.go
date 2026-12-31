package threatdetect

/*
	secrets.go

	Finds secrets in responses that the OWASP rules do not know
*/

import (
	"bytes"
	"fmt"
	"regexp"
)

// IDs of the rules below, to exclude them
const (
	rulePrivateKey = "private-key"
	ruleAWSKey     = "aws-access-key"
	ruleCard       = "payment-card"
	ruleDump       = "database-dump"  //Response, see observeResponse
	ruleConsole    = "script-console" //Request, see reportScript
)

var secretRules = []string{rulePrivateKey, ruleAWSKey, ruleCard, ruleDump, ruleConsole}

// secret describes something that was found, without the secret itself
type secret struct {
	id       string
	name     string
	detail   string
	critical bool
	start    int    //Position of the first one
	masked   string //Enough to recognize it, but not to use it
}

// The key has to follow, documentation often shows only the first line. JSON contains \n as text
var privateKey = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ ){0,2}PRIVATE KEY(?: BLOCK)?-----(?:\s|\\r|\\n)*[A-Za-z0-9+/=]{20}`)

var awsKeyID = regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z2-7]{16}\b`)

// Presigned URLs and upload forms contain the key ID on purpose
var awsPublicKeyID = regexp.MustCompile(`(?i)(?:x-amz-credential|awsaccesskeyid)[^\s<>]{0,3}(?:\s*value=)?["']?$`)

// 15 or 16 digits, in one block or in the groups printed on a card
var cardNumber = regexp.MustCompile(`\b(?:\d{15,16}|\d{4}[ -]\d{4}[ -]\d{4}[ -]\d{4}|\d{4}[ -]\d{6}[ -]\d{5})\b`)

// Visa, Mastercard, American Express, Discover and JCB
var cardPrefix = regexp.MustCompile(`^(?:4\d{15}|5[1-5]\d{14}|2(?:22[1-9]|2[3-9]\d|[3-6]\d\d|7[01]\d|720)\d{12}|3[47]\d{13}|6(?:011|5\d\d)\d{12}|35(?:2[89]|[3-8]\d)\d{12})$`)

// findSecrets returns what was found, without the secrets themselves
func findSecrets(text []byte) []secret {
	found := []secret{}
	if position := privateKey.FindIndex(text); position != nil {
		found = append(found, secret{rulePrivateKey, "Private key", "the response contains a private key", true, position[0], "-----BEGIN ... PRIVATE KEY-----"})
	}
	for _, position := range awsKeyID.FindAllIndex(text, -1) {
		before := text[max(0, position[0]-60):position[0]]
		//AWS uses IDs with this ending in its documentation
		if !bytes.HasSuffix(text[:position[1]], []byte("EXAMPLE")) && !awsPublicKeyID.Match(before) {
			found = append(found, secret{ruleAWSKey, "AWS access key", "the response contains an AWS access key ID", true,
				position[0], string(text[position[0]:position[0]+4]) + "..." + string(text[position[1]-4:position[1]])})
			break
		}
	}
	//One in ten random numbers with a card prefix passes the checksum, e.g. shipment numbers.
	//That is why this is not critical
	if count, start, lastDigits := countCards(text); count > 0 {
		found = append(found, secret{ruleCard, "Payment card number", fmt.Sprintf("%d possible card numbers in the response", count), false,
			start, "ending in " + lastDigits})
	}
	return found
}

// countCards returns how many different numbers look like a payment card, with the position and
// the last four digits of the first one
func countCards(text []byte) (count int, first int, lastDigits string) {
	cards := map[string]bool{}
	for _, position := range cardNumber.FindAllIndex(text, -1) {
		start, end := position[0], position[1]
		if start > 0 && bytes.IndexByte([]byte(".-"), text[start-1]) != -1 || end < len(text)-1 && text[end] == '-' {
			//Part of a decimal number or of a longer ID
			continue
		}
		digits := bytes.Map(func(char rune) rune {
			if char == ' ' || char == '-' {
				return -1
			}
			return char
		}, text[start:end])
		if cardPrefix.Match(digits) && luhn(digits) {
			if len(cards) == 0 {
				first, lastDigits = start, string(digits[len(digits)-4:])
			}
			cards[string(digits)] = true
		}
	}
	return len(cards), first, lastDigits
}

// luhn verifies the checksum of a card number
func luhn(digits []byte) bool {
	sum := 0
	for i := range digits {
		digit := int(digits[len(digits)-1-i] - '0')
		if i%2 == 1 {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum += digit
	}
	return sum%10 == 0
}
