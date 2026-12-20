// Command antispam-calibrate evaluates a deleted-messages export offline.
package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"

	"saxbot/antispam"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./cmd/antispam-calibrate <deleted_messages.csv>")
	}
	file, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	if err := evaluate(file, os.Stdout, os.Stderr); err != nil {
		log.Fatal(err)
	}
}

func evaluate(input io.Reader, output, summary io.Writer) error {
	reader, writer := csv.NewReader(input), csv.NewWriter(output)
	header, err := reader.Read()
	if err != nil {
		return err
	}
	idIndex, textIndex := slices.Index(header, "id"), slices.Index(header, "text")
	if idIndex < 0 || textIndex < 0 {
		return errors.New("CSV must contain id and text columns")
	}
	if err := writer.Write([]string{"id", "classification", "score", "rules", "hard_rule", "template_id"}); err != nil {
		return err
	}
	counts := make(map[antispam.Classification]int)
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		result := antispam.Classify(row[textIndex], false)
		counts[result.Classification]++
		rules := make([]string, 0, len(result.Rules))
		for _, rule := range result.Rules {
			rules = append(rules, fmt.Sprintf("%s=%d", rule.Rule, rule.Points))
		}
		if err := writer.Write([]string{
			row[idIndex], string(result.Classification), strconv.Itoa(result.Score),
			strings.Join(rules, " "), result.HardRule, result.TemplateID,
		}); err != nil {
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}
	for _, classification := range []antispam.Classification{antispam.Clean, antispam.Suspicious, antispam.Spam} {
		if _, err := fmt.Fprintf(summary, "%s %d\n", classification, counts[classification]); err != nil {
			return err
		}
	}
	return nil
}
