package geodb

import (
	"bytes"
	"encoding/csv"
	"io"
	"strings"

	"github.com/sofyan48/connector/mod/netutils"
)

func (s *Store) search(ip string) string {
	if strings.Contains(ip, ",") {
		//This is a CF proxied request. We only need the front part
		//Example 219.71.102.145, 172.71.139.178
		ip = strings.Split(ip, ",")[0]
		ip = strings.TrimSpace(ip)
	}

	//Get the current dataset snapshot, it might be swapped out by a
	//database update while this lookup is running
	dataset := s.dataset.Load()
	if dataset == nil {
		return ""
	}

	//Search in geotrie tree
	cc := ""
	if netutils.IsIPv6(ip) {
		cc = dataset.geotrieIpv6.search(ip)
	} else {
		cc = dataset.geotrie.search(ip)
	}
	return cc
}

// Construct the trie data structure for quick lookup
func constrctTrieTree(data [][]string) *trie {
	tt := newTrie()
	for _, entry := range data {
		if len(entry) < 3 {
			continue
		}
		tt.insertRange(entry[0], entry[1], entry[2])
	}

	// Sort the ranges for binary search after all inserts
	tt.build()

	return tt
}

// Parse the embedded csv as ipstart, ipend and country code entries
func parseCSV(content []byte) ([][]string, error) {
	var records [][]string
	r := csv.NewReader(bytes.NewReader(content))
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}
