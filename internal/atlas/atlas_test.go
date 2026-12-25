package atlas

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
)

var fake = map[string]string{
	"People.csv": "\ufeffpersonLookup,displayTitle,gender,alsoCalled,birthYear,deathYear,verses,father,mother,partners,children,siblings,dictText\n" +
		"moses_1,Moses,Male,,-1570,-1450,\"Exod.14.1,Exod.14.21\",amram_1,,,,aaron_1,\"Drawn out ([Ex. 2:10](/exod#Exod.2.10)).\"\n" +
		"aaron_1,Aaron,Male,,,,Exod.14.1,amram_1,,,,moses_1,\n",
	"Places.csv": "placeLookup,displayTitle,aliases,featureType,latitude,longitude,precision,verses,dictText\n" +
		"red_sea_1,Red Sea,Sea of Reeds,Water,28.5,33.1,Rough,Exod.14.21,A sea.\n",
	"Events.csv": "title,eventID,startDate,duration,partOf,verses,participants,locations,sortKey\n" +
		"Crossing the sea,2,-1490,1D,,\"Exod.14.21,Exod.14.22\",moses_1,red_sea_1,-1489.9\n" +
		"Crucifixion,3,0030-04-04,1D,,John.19.18,,,30.4\n" +
		"Creation,1,-4003,7D,,Gen.1.1,,,-4002.9\n",
}

func newService(t *testing.T) (*Service, *command.Registry) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(fake[strings.TrimPrefix(r.URL.Path, "/")]))
	}))
	t.Cleanup(srv.Close)
	s := &Service{Dir: t.TempDir(), Base: srv.URL + "/", HTTP: srv.Client()}
	for name, body := range fake {
		sum := sha256.Sum256([]byte(body))
		s.Files = append(s.Files, file{name, int64(len(body)), hex.EncodeToString(sum[:])})
	}
	r := command.NewRegistry()
	s.Register(r)
	return s, r
}

func TestInstallAndQuery(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	if _, err := s.events(ctx, nil, EventsParams{}); err == nil {
		t.Fatal("want an error before install")
	}
	if err := s.install(ctx); err != nil {
		t.Fatal(err)
	}
	st, err := s.status(ctx)
	if err != nil || !st.Installed || st.People != 2 || st.Places != 1 || st.Events != 3 {
		t.Fatalf("%+v %v", st, err)
	}
	all, err := s.events(ctx, nil, EventsParams{})
	if err != nil || all.Total != 3 || all.Events[0].Date != "4004 BC" || all.Events[2].Date != "AD 30" {
		t.Fatalf("%+v %v", all, err)
	}
	in, err := s.events(ctx, nil, EventsParams{Ref: "Exod 14"})
	if err != nil || in.Total != 1 || in.Events[0].Ref != "Exodus 14:21" || in.Events[0].People[0].Name != "Moses" || in.Events[0].Places[0].Name != "Red Sea" {
		t.Fatalf("%+v %v", in, err)
	}
	found, err := s.find(ctx, nil, FindParams{Q: "reeds"})
	if err != nil || len(found.Things) != 1 || found.Things[0].ID != "red_sea_1" {
		t.Fatalf("%+v %v", found, err)
	}
	if found, _ = s.find(ctx, nil, FindParams{Q: "%"}); len(found.Things) != 0 {
		t.Fatalf("%% is not a wildcard: %+v", found)
	}
	d, err := s.show(ctx, nil, ShowParams{ID: "moses_1"})
	if err != nil || d.Born != "1571 BC" || d.Description != "Drawn out (Ex. 2:10)." || len(d.Family) != 1 || d.Family[0].Name != "Aaron" ||
		len(d.Refs) != 2 || len(d.Events) != 1 {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestWrongFileKeepsWhatWasThere(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	if err := s.install(ctx); err != nil {
		t.Fatal(err)
	}
	s.Files[0].SHA256 = strings.Repeat("0", 64)
	if err := s.install(ctx); err == nil {
		t.Fatal("want a checksum error")
	}
	if st, err := s.status(ctx); err != nil || !st.Installed {
		t.Fatalf("%+v %v", st, err)
	}
}
