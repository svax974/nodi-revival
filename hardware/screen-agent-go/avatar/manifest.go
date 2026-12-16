package avatar

// JSON shape of avatar.json. Unknown fields are ignored on purpose: the
// standard keeps a schemaVersion forward compatible and forbids acting on them.

type manifest struct {
	SchemaVersion int               `json:"schemaVersion"`
	Version       string            `json:"version"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	License       string            `json:"license"`
	Kind          string            `json:"kind"`
	Preview       string            `json:"preview"`
	Theme         *themeJSON        `json:"theme"`
	Procedural    *proceduralJSON   `json:"procedural"`
	Vector        *vectorJSON       `json:"vector"`
	Reactions     *reactionsJSON    `json:"reactions"`
	Accent        *accentJSON       `json:"accent"`
	Sounds        map[string]string `json:"sounds"`
}

type themeJSON struct {
	Brightness   string `json:"brightness"`
	Background   string `json:"background"`
	Surface      string `json:"surface"`
	Primary      string `json:"primary"`
	Secondary    string `json:"secondary"`
	OnPrimary    string `json:"onPrimary"`
	OnSecondary  string `json:"onSecondary"`
	OnBackground string `json:"onBackground"`
	OnSurface    string `json:"onSurface"`
}

type proceduralJSON struct {
	Painter string `json:"painter"`
}

type vectorJSON struct {
	Canvas *struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"canvas"`
	Colors *struct {
		Background string `json:"background"`
		Foreground string `json:"foreground"`
		Accent     string `json:"accent"`
	} `json:"colors"`
	Render *struct {
		PixelGrid int `json:"pixelGrid"`
	} `json:"render"`
	DefaultExpression string `json:"defaultExpression"`
	Expressions       []struct {
		ID         string `json:"id"`
		MouthCurve int    `json:"mouthCurve"`
	} `json:"expressions"`
	Parts []struct {
		ID     string `json:"id"`
		File   string `json:"file"`
		Mirror bool   `json:"mirror"`
		Role   string `json:"role"`
		Color  string `json:"color"`
	} `json:"parts"`
	Speech *struct {
		MouthTop *int `json:"mouthTop"`
	} `json:"speech"`
}

type reactionsJSON struct {
	States map[string]string `json:"states"`
	Moods  map[string]string `json:"moods"`
}

// rawPolygon keeps vertices as slices so a vertex with other than two
// coordinates is detected instead of silently truncated.
type rawPolygon [][]int

// mouthFile is the content of a part with role "mouth".
type mouthFile struct {
	Rest    map[string]rawPolygon `json:"rest"`
	Visemes map[string]rawPolygon `json:"visemes"`
}
