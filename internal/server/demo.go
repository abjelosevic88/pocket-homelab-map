package server

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"net/http"
	"time"

	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// ---- demo data (DEMO_DATA=true) ----
//
// The owner gets a few spots, lines and views of their own, and every
// layer of the other apps is made up here — a person living in Sarajevo,
// working across town, out on the mountains at weekends, with a few trips
// — so the map is full without any other app on the box. Nothing calls out.

type ll = [2]float64

var (
	demoHome = ll{43.8563, 18.4131}
	demoWork = ll{43.8486, 18.3729}
)

type demoPlace struct {
	name, kind, city string
	at               ll
	want             bool
}

var demoPlaces = []demoPlace{
	{"Ćevabdžinica Željo", "restaurant", "Sarajevo", ll{43.8594, 18.4306}, false},
	{"Zlatna Ribica", "bar", "Sarajevo", ll{43.8581, 18.4211}, false},
	{"Kawa", "cafe", "Sarajevo", ll{43.8578, 18.4166}, false},
	{"Vijećnica", "sight", "Sarajevo", ll{43.8591, 18.4337}, false},
	{"Yellow Fortress", "viewpoint", "Sarajevo", ll{43.8618, 18.4370}, false},
	{"Baščaršija", "sight", "Sarajevo", ll{43.8597, 18.4313}, false},
	{"Buregdžinica Bosna", "street_food", "Sarajevo", ll{43.8593, 18.4282}, false},
	{"National Museum", "museum", "Sarajevo", ll{43.8552, 18.4025}, false},
	{"Vrelo Bosne", "park", "Ilidža", ll{43.8186, 18.2690}, false},
	{"Tunnel of Hope", "museum", "Butmir", ll{43.8219, 18.3376}, true},
	{"Stari Most", "sight", "Mostar", ll{43.3373, 17.8150}, false},
	{"Restoran Šadrvan", "restaurant", "Mostar", ll{43.3378, 17.8145}, false},
	{"Blagaj Tekija", "sight", "Blagaj", ll{43.2569, 17.8868}, false},
	{"Kravica waterfalls", "nature", "Ljubuški", ll{43.1567, 17.6084}, true},
	{"Lukomir", "nature", "Bjelašnica", ll{43.6448, 18.1983}, false},
	{"Stradun", "sight", "Dubrovnik", ll{42.6410, 18.1100}, false},
	{"Hotel Kazbek", "hotel", "Dubrovnik", ll{42.6489, 18.0950}, false},
	{"Kotor old town walls", "viewpoint", "Kotor", ll{42.4247, 18.7712}, true},
	{"Café Central", "cafe", "Vienna", ll{48.2104, 16.3655}, false},
	{"Naschmarkt", "market", "Vienna", ll{48.1984, 16.3637}, false},
}

type demoTrail struct {
	name, activity, region string
	via                    []ll
	back                   bool
}

var demoTrails = []demoTrail{
	{"Trebević from the cable car", "hike", "Trebević", []ll{{43.8467, 18.4486}, {43.8421, 18.4529}, {43.8372, 18.4561}, {43.8318, 18.4569}, {43.8256, 18.4524}, {43.8301, 18.4470}, {43.8366, 18.4431}, {43.8467, 18.4486}}, false},
	{"Bjelašnica summit", "hike", "Bjelašnica", []ll{{43.7372, 18.2614}, {43.7311, 18.2601}, {43.7254, 18.2588}, {43.7192, 18.2570}, {43.7116, 18.2551}}, true},
	{"Umoljani to Lukomir", "hike", "Bjelašnica", []ll{{43.6623, 18.2316}, {43.6581, 18.2232}, {43.6532, 18.2141}, {43.6490, 18.2060}, {43.6448, 18.1983}}, true},
	{"Skakavac waterfall", "hike", "Nahorevo", []ll{{43.9356, 18.4505}, {43.9398, 18.4471}, {43.9441, 18.4425}, {43.9483, 18.4380}}, true},
	{"Sarajevo – Vrelo Bosne loop", "bike", "Sarajevo", []ll{{43.8569, 18.4063}, {43.8522, 18.3780}, {43.8436, 18.3450}, {43.8299, 18.3101}, {43.8186, 18.2690}, {43.8168, 18.3010}, {43.8268, 18.3390}, {43.8455, 18.3810}, {43.8569, 18.4063}}, false},
	{"Jahorina: Ogorjelica", "hike", "Jahorina", []ll{{43.7330, 18.5660}, {43.7290, 18.5722}, {43.7248, 18.5790}, {43.7192, 18.5876}, {43.7243, 18.5841}, {43.7301, 18.5731}, {43.7330, 18.5660}}, false},
}

type demoTrip struct {
	name, dest string
	at         ll
	ago, days  int // starts this many days ago, lasts days
	road       []ll
	color      string
}

var demoTrips = []demoTrip{
	{"Weekend in Mostar", "Mostar", ll{43.3438, 17.8078}, 12, 2, []ll{demoHome, {43.8256, 18.3060}, {43.6900, 18.0300}, {43.6500, 17.9600}, {43.5200, 17.9400}, {43.3438, 17.8078}}, "#ea580c"},
	{"Dubrovnik by the sea", "Dubrovnik", ll{42.6507, 18.0944}, 46, 4, []ll{demoHome, {43.3438, 17.8078}, {43.0600, 17.6500}, {42.9000, 17.7300}, {42.6507, 18.0944}}, "#0891b2"},
	{"Vienna for work", "Vienna", ll{48.2082, 16.3738}, 80, 3, nil, "#7c3aed"},
	{"Kotor and the bay", "Kotor", ll{42.4247, 18.7712}, -16, 3, nil, "#16a34a"},
}

// demoRand is the same made-up world every time, per layer.
func demoRand(key string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return rand.New(rand.NewSource(42 + int64(h.Sum64()%1000)))
}

// wiggle draws a path through points with the gentle bends of a real road
// or path: each stretch bows a little to one side, with a small tremble.
func wiggle(r *rand.Rand, via []ll, step float64, amp float64) [][2]float64 {
	out := [][2]float64{}
	for i := 1; i < len(via); i++ {
		a, b := via[i-1], via[i]
		d := math.Hypot(b[0]-a[0], b[1]-a[1])
		n := int(math.Max(2, d/step))
		bow := (r.Float64() - .5) * math.Min(amp, d*.25)
		nx, ny := -(b[1]-a[1])/math.Max(d, 1e-9), (b[0]-a[0])/math.Max(d, 1e-9)
		for k := 0; k < n; k++ {
			t := float64(k) / float64(n)
			off := bow*math.Sin(t*math.Pi) + (r.Float64()-.5)*math.Min(amp, d*.25)*.12
			out = append(out, [2]float64{round6(a[0] + (b[0]-a[0])*t + nx*off), round6(a[1] + (b[1]-a[1])*t + ny*off)})
		}
	}
	last := via[len(via)-1]
	return append(out, [2]float64{last[0], last[1]})
}

func jitter(r *rand.Rand, p ll, m float64) ll {
	return ll{round6(p[0] + (r.Float64()-.5)*m), round6(p[1] + (r.Float64()-.5)*m*1.4)}
}

func ago(n int) string { return store.AddDays(store.Today(), -n) }

// demoLayer makes up a layer of another app for the window.
func (s *Server) demoLayer(l *layerDef, w window) []Feature {
	r := demoRand(l.Key)
	out := []Feature{}
	add := func(f Feature) {
		if f.Date != "" && l.Dated && !w.has(f.Date) && !(f.End != "" && w.overlaps(f.Date, f.End)) {
			return
		}
		f.Layer = l.Key
		if f.Kind == "" {
			f.Kind = "point"
		}
		if f.Kind == "line" && len(f.Line) > 0 {
			f.Lat, f.Lng = f.Line[0][0], f.Line[0][1]
		}
		out = append(out, f)
	}
	const days = 150
	switch l.Key {
	case "movement.tracks":
		for d := 0; d < days; d++ {
			date := ago(d)
			wd := time.Now().AddDate(0, 0, -d).Weekday()
			n := 0
			journey := func(mode string, via []ll, at string, km float64) {
				n++
				line := wiggle(r, via, .004, .003)
				add(Feature{ID: fmt.Sprintf("movement.tracks:%s-%d", date, n), Kind: "line", Icon: "mode-" + mode, Title: modeWords[mode], Sub: at,
					Line: line, Date: date, Time: at[:5], Color: modeColor[mode], Facts: []string{fmtKm(lineLength(line))}})
			}
			if trip := demoTripOn(d); trip != nil {
				if d == trip.ago && len(trip.road) > 0 {
					journey("driving", trip.road, "08:30–11:45", 0)
				}
				continue
			}
			if wd != time.Saturday && wd != time.Sunday {
				journey("driving", []ll{demoHome, {43.8540, 18.3990}, {43.8510, 18.3850}, demoWork}, "08:05–08:24", 0)
				if r.Intn(3) == 0 {
					journey("walking", []ll{demoWork, jitter(r, demoWork, .01), demoWork}, "12:30–13:05", 0)
				}
				journey("driving", []ll{demoWork, {43.8510, 18.3850}, {43.8540, 18.3990}, demoHome}, "17:10–17:34", 0)
				if r.Intn(2) == 0 {
					journey("walking", []ll{demoHome, {43.8578, 18.4166}, {43.8594, 18.4306}, {43.8618, 18.4370}, demoHome}, "19:20–20:35", 0)
				}
			} else {
				switch r.Intn(4) {
				case 0:
					t := demoTrails[r.Intn(len(demoTrails))]
					journey("driving", []ll{demoHome, t.via[0]}, "08:40–09:30", 0)
					mode := "walking"
					if t.activity == "bike" {
						mode = "cycling"
					}
					journey(mode, t.via, "09:40–13:15", 0)
				case 1:
					journey("cycling", demoTrails[4].via, "10:00–12:10", 0)
				default:
					journey("walking", []ll{demoHome, {43.8597, 18.4313}, {43.8591, 18.4337}, {43.8618, 18.4370}, {43.8581, 18.4211}, demoHome}, "11:00–13:30", 0)
				}
			}
		}
	case "movement.visits":
		for d := 0; d < days; d++ {
			date := ago(d)
			if demoTripOn(d) != nil {
				t := demoTripOn(d)
				add(Feature{ID: fmt.Sprintf("movement.visits:%s-t", date), Icon: "stop", Title: t.dest, Lat: t.at[0], Lng: t.at[1], Date: date, Time: "12:00", Facts: []string{"5 h"}})
				continue
			}
			wd := time.Now().AddDate(0, 0, -d).Weekday()
			if wd != time.Saturday && wd != time.Sunday {
				add(Feature{ID: fmt.Sprintf("movement.visits:%s-w", date), Icon: "stop", Title: "Work", Sub: "Sarajevo", Lat: demoWork[0], Lng: demoWork[1], Date: date, Time: "08:24", Facts: []string{"08:24–17:10", "8 h 46 min"}})
			}
			p := demoPlaces[r.Intn(9)]
			add(Feature{ID: fmt.Sprintf("movement.visits:%s-p", date), Icon: "stop", Title: p.name, Sub: p.city, Lat: p.at[0], Lng: p.at[1], Date: date, Time: "19:40", Facts: []string{"19:40–20:25", "45 min"}})
		}
	case "places":
		for i, p := range demoPlaces {
			f := Feature{ID: fmt.Sprintf("places:%d", i+1), Icon: firstNonEmpty(placeIcon[p.kind], "star"), Title: p.name, Sub: p.city, Lat: p.at[0], Lng: p.at[1]}
			if p.want {
				f.Facts, f.Color = []string{"Want to go"}, "#f59e0b"
			} else {
				f.Date = ago(r.Intn(120))
				f.Facts = []string{fmt.Sprintf("Been %d×", 1+r.Intn(9))}
			}
			add(f)
		}
	case "trails.routes":
		for i, t := range demoTrails {
			line := wiggle(r, t.via, .0015, .0012)
			if t.back {
				for k := len(line) - 2; k >= 0; k-- {
					line = append(line, line[k])
				}
			}
			add(Feature{ID: fmt.Sprintf("trails.routes:%d", i+1), Kind: "line", Icon: "mountain", Title: t.name, Sub: joinNonEmpty(" · ", trailWords[t.activity], t.region),
				Line: thinLine(line, 80), Facts: []string{fmtKm(lineLength(line)), fmt.Sprintf("%d m up", 150+r.Intn(800))}})
		}
	case "trails.outings":
		for i, d := range []int{3, 10, 17, 31, 38, 52, 66, 73, 94, 115, -2, -9} {
			t := demoTrails[(i*5+1)%len(demoTrails)]
			status := "Done"
			if d < 0 {
				status = "Planned"
			}
			add(Feature{ID: fmt.Sprintf("trails.outings:%d", i+1), Kind: "line", Icon: "flag", Title: t.name, Sub: status, Line: thinLine(wiggle(r, t.via, .0015, .0012), 80),
				Date: ago(d), Time: "09:00", Facts: []string{trailWords[t.activity]}})
		}
	case "travel.trips":
		for i, t := range demoTrips {
			from := ago(t.ago)
			to := store.AddDays(from, t.days-1)
			add(Feature{ID: fmt.Sprintf("travel.trips:%d", i+1), Icon: "plane", Title: t.name, Sub: t.dest, Lat: t.at[0], Lng: t.at[1], Date: from, End: to, Color: t.color,
				Facts: []string{from + " – " + to}})
		}
	case "photos":
		n := 0
		shoot := func(at ll, date, city string, k int) {
			for j := 0; j < k; j++ {
				n++
				p := jitter(r, at, .006)
				add(Feature{ID: fmt.Sprintf("photos:demo-%d", n), Icon: "camera", Title: city, Sub: fmt.Sprintf("IMG_%04d.jpg", 4100+n), Lat: p[0], Lng: p[1],
					Date: date, Time: fmt.Sprintf("%02d:%02d", 9+r.Intn(10), r.Intn(60)), Thumb: fmt.Sprintf("/api/v1/photos/demo-%d/thumb", n)})
			}
		}
		for _, t := range demoTrips {
			for d := 0; d < t.days; d++ {
				shoot(t.at, ago(t.ago-d), t.dest, 3+r.Intn(5))
			}
		}
		for d := 0; d < days; d += 3 + r.Intn(5) {
			p := demoPlaces[r.Intn(9)]
			shoot(p.at, ago(d), p.city, 1+r.Intn(3))
		}
		for i, d := range []int{3, 10, 17, 31} {
			t := demoTrails[(i*5+1)%len(demoTrails)]
			shoot(t.via[len(t.via)/2], ago(d), t.region, 4)
		}
	case "money.payments":
		for d := 0; d < days; d++ {
			if r.Intn(3) == 0 {
				continue
			}
			p := demoPlaces[r.Intn(9)]
			if t := demoTripOn(d); t != nil {
				p = demoPlace{name: "Konoba in " + t.dest, city: t.dest, at: jitter(r, t.at, .01)}
			}
			add(Feature{ID: fmt.Sprintf("money.payments:%d", d), Icon: "wallet", Title: p.name, Sub: joinNonEmpty(" · ", "Eating out", p.city), Lat: p.at[0], Lng: p.at[1],
				Date: ago(d), Time: fmt.Sprintf("%02d:%02d", 12+r.Intn(9), r.Intn(60)), Facts: []string{moneyText(-float64(800+r.Intn(5200)), "BAM")}})
		}
	case "garage.fuel":
		stations := []demoPlace{{"Hifa Otoka", "", "", ll{43.8489, 18.3640}, false}, {"Energopetrol Marijin Dvor", "", "", ll{43.8552, 18.4004}, false}, {"INA Mostar", "", "", ll{43.3540, 17.8120}, false}}
		for d := 4; d < days; d += 9 + r.Intn(6) {
			st := stations[r.Intn(2)]
			if demoTripOn(d) != nil {
				st = stations[2]
			}
			add(Feature{ID: fmt.Sprintf("garage.fuel:1-%d", d), Icon: "fuel", Title: st.name, Sub: "Škoda Octavia", Lat: st.at[0], Lng: st.at[1], Date: ago(d),
				Facts: []string{fmt.Sprintf("%.1f l", 30+r.Float64()*20), fmt.Sprintf("%.2f BAM", 80+r.Float64()*45)}})
		}
	case "league.games":
		for d := 1; d < days; d += 7 {
			add(Feature{ID: fmt.Sprintf("league.games:%d", d), Icon: "ball", Title: "Thursday football", Sub: "Mali fudbal · Skenderija", Lat: 43.8545, Lng: 18.4129, Date: ago(d), Time: "20:00",
				Facts: []string{"Terezija bb, Sarajevo"}})
		}
	case "weather.places":
		for i, p := range []demoPlace{{"Sarajevo", "", "Bosnia and Herzegovina", demoHome, false}, {"Mostar", "", "Bosnia and Herzegovina", ll{43.3438, 17.8078}, false}, {"Jahorina", "", "Bosnia and Herzegovina", ll{43.7330, 18.5660}, false}} {
			f := Feature{ID: fmt.Sprintf("weather.places:%d", i+1), Icon: "sun", Title: p.name, Sub: p.city, Lat: p.at[0], Lng: p.at[1]}
			if i == 0 {
				f.Facts = []string{"Home"}
			}
			add(f)
		}
	}
	return out
}

// demoTripOn is the trip on a day (days ago), if any.
func demoTripOn(d int) *demoTrip {
	for i := range demoTrips {
		t := &demoTrips[i]
		if d <= t.ago && d > t.ago-t.days {
			return t
		}
	}
	return nil
}

// demoThumb is a small made-up picture for a demo photo (a sky, hills and a sun).
func demoThumb(w http.ResponseWriter, id string) {
	r := demoRand(id)
	skies := [][2]string{{"#7dd3fc", "#e0f2fe"}, {"#fda4af", "#fde68a"}, {"#a5b4fc", "#e0e7ff"}, {"#5eead4", "#ecfeff"}, {"#fdba74", "#fef3c7"}}
	hills := []string{"#15803d", "#166534", "#0f766e", "#4d7c0f", "#78716c"}
	sky := skies[r.Intn(len(skies))]
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 120"><defs><linearGradient id="s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient></defs>`+
		`<rect width="120" height="120" fill="url(#s)"/><circle cx="%d" cy="%d" r="11" fill="#fff7d6"/>`+
		`<path d="M0 %d Q30 %d 60 %d T120 %d V120 H0Z" fill="%s"/><path d="M0 %d Q40 %d 80 %d T120 %d V120 H0Z" fill="%s" opacity=".85"/></svg>`,
		sky[0], sky[1], 25+r.Intn(70), 18+r.Intn(20), 70+r.Intn(10), 50+r.Intn(15), 75, 72, hills[r.Intn(len(hills))], 90, 80+r.Intn(10), 95, 88, hills[r.Intn(len(hills))])
}

// seedDemo gives the owner their own spots, lines and views (once).
func (s *Server) seedDemo(ctx context.Context, uid int64) error {
	ctx = context.WithoutCancel(ctx)
	if n := s.store.CountsFor(ctx, uid)["spots"]; n > 0 {
		return nil
	}
	r := rand.New(rand.NewSource(42))
	spots := []struct {
		name, kind, list, note, addr string
		at                           ll
		ago                          int
	}{
		{"Home", "home", "", "", "Titova, Sarajevo", demoHome, -1},
		{"Work", "work", "", "", "Zmaja od Bosne, Sarajevo", demoWork, -1},
		{"Bench with the best sunset", "view", "Favourites", "Bring a coffee from Kawa on the way up.", "Bijela tabija", ll{43.8627, 18.4400}, 9},
		{"Swim spot on the Neretva", "nature", "Favourites", "Cold, clear water below the old bridge in Konjic.", "Konjic", ll{43.6512, 17.9620}, 40},
		{"Pita at Sač", "food", "Favourites", "The burek before noon, before it runs out.", "Bravadžiluk, Sarajevo", ll{43.8595, 18.4295}, 21},
		{"Sutjeska and Maglić", "nature", "Want to go", "The primeval forest of Perućica, and the highest top of the country.", "Tjentište", ll{43.3486, 18.6908}, -1},
		{"Una waterfalls at Štrbački buk", "nature", "Want to go", "Go in June when the water is high.", "Una national park", ll{44.6176, 16.0436}, -1},
		{"Počitelj", "culture", "Want to go", "The stone town on the way to the sea.", "Počitelj", ll{43.1347, 17.7316}, -1},
		{"Vrelo Bune by bike", "sport", "Want to go", "", "Blagaj", ll{43.2569, 17.8868}, -1},
		{"Car park under Bjelašnica", "parking", "", "Free in summer.", "Babin Do", ll{43.7372, 18.2614}, 66},
		{"Camp at Prokoško lake", "camp", "Summer 2026", "Wild camping by the lake; cows at dawn.", "Vranica", ll{43.9640, 17.7700}, 115},
		{"Roastery in Mostar", "coffee", "Summer 2026", "", "Mostar", ll{43.3402, 17.8125}, 12},
	}
	for _, p := range spots {
		sp := &store.Spot{Name: p.name, Kind: p.kind, List: p.list, Note: p.note, Address: p.addr, Lat: p.at[0], Lng: p.at[1]}
		if p.ago >= 0 {
			sp.Date = ago(p.ago)
		}
		if err := s.store.CreateSpot(ctx, uid, sp); err != nil {
			return err
		}
	}
	lines := []struct {
		name, list, color, note string
		via                     []ll
		ago                     int
	}{
		{"Old town walk for visitors", "Favourites", "#e11d48", "The walk I take friends on: Baščaršija, the Latin Bridge, the fortress at sunset.",
			[]ll{{43.8581, 18.4211}, {43.8578, 18.4280}, {43.8597, 18.4313}, {43.8591, 18.4337}, {43.8603, 18.4352}, {43.8618, 18.4370}, {43.8627, 18.4400}}, -1},
		{"Via Dinarica: Prenj stage", "Want to go", "#7c3aed", "From the Via Dinarica site (GPX).",
			[]ll{{43.5500, 17.8850}, {43.5440, 17.9010}, {43.5370, 17.9160}, {43.5290, 17.9250}, {43.5190, 17.9410}, {43.5100, 17.9560}}, -1},
		{"Ferry route Ploče – Trpanj", "Summer 2026", "#0891b2", "",
			[]ll{{43.0500, 17.4300}, {43.0300, 17.3700}, {43.0100, 17.2700}}, 44},
	}
	for _, l := range lines {
		pts := wiggle(r, l.via, .001, .0008)
		date := ""
		if l.ago >= 0 {
			date = ago(l.ago)
		}
		name, list, color, note := l.name, l.list, l.color, l.note
		ln := &store.Line{}
		if err := (lineIn{Name: &name, List: &list, Color: &color, Note: &note, Line: &pts, Date: &date}).apply(ln); err != nil {
			return err
		}
		if err := s.store.CreateLine(ctx, uid, ln); err != nil {
			return err
		}
	}
	views := []store.View{
		{Name: "This summer's trips", Layers: []string{"travel.trips", "photos", "movement.tracks", "spots"}, Period: "90d"},
		{Name: "Mountains", Layers: []string{"trails.routes", "trails.outings", "spots", "lines"}, Period: "all", Lat: ptr(43.76), Lng: ptr(18.36), Zoom: 10},
		{Name: "Where I eat", Layers: []string{"places", "money.payments"}, Period: "30d", Lat: ptr(43.858), Lng: ptr(18.42), Zoom: 15},
	}
	for i := range views {
		if err := s.store.CreateView(ctx, uid, &views[i]); err != nil {
			return err
		}
	}
	s.log.Info("demo data seeded", "user", uid)
	return nil
}
