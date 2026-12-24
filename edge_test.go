package main

import (
	"testing"
	"time"
)

func TestEdge(t *testing.T) {
	d := Domain{Name: "WWW.Example.com.", Expiry: "2027-01-01", Certificate: "2026-12-01", CDN: &CDN{Provider: "test", CNAME: "edge.example.com", Origin: "192.0.2.10", Enabled: true, Protocol: "https", Port: 443}}
	now := time.Date(2026, 12, 2, 23, 0, 0, 0, time.UTC)
	if e := d.validate(); e != nil {
		t.Fatal(e)
	}
	d.check(now)
	if d.Name != "www.example.com" || len(d.Warnings) != 3 {
		t.Fatal(d)
	}
	d.Records = []DNSRecord{{"CNAME", "EDGE.example.com.", 600}}
	if e := d.validate(); e != nil {
		t.Fatal(e)
	}
	d.check(now)
	if len(d.Warnings) != 2 {
		t.Fatal(d)
	}
	for _, records := range [][]DNSRecord{{{"A", "::1", 1}}, {{"A", "1.1.1.1", 1}, {"A", "1.1.1.1", 1}}, {{"CNAME", "www.example.com", 60}}, {{"CNAME", "a.example.org", 60}, {"TXT", "text", 60}}} {
		d.Records = records
		if d.validate() == nil {
			t.Fatal(records)
		}
	}
	d.Records = nil
	d.CDN.Origin = d.Name
	if d.validate() == nil {
		t.Fatal("origin loop")
	}
}
