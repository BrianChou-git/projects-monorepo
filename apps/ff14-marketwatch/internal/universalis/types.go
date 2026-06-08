package universalis

// CurrentResponse holds the current market board data for a single item in a world or DC.
// Field names match the Universalis v2 API JSON response.
type CurrentResponse struct {
	ItemID              int       `json:"itemID"`
	WorldID             int       `json:"worldID,omitempty"`
	WorldName           string    `json:"worldName,omitempty"`
	LastUploadTime      int64     `json:"lastUploadTime"`
	MinPrice            int       `json:"minPrice"`
	MinPriceNQ          int       `json:"minPriceNQ"`
	MinPriceHQ          int       `json:"minPriceHQ"`
	CurrentAveragePrice float64   `json:"currentAveragePrice"`
	RegularSaleVelocity float64   `json:"regularSaleVelocity"`
	NqSaleVelocity      float64   `json:"nqSaleVelocity"`
	HqSaleVelocity      float64   `json:"hqSaleVelocity"`
	UnitsForSale        int       `json:"unitsForSale"`
	UnitsSold           int       `json:"unitsSold"`
	Listings            []Listing `json:"listings"`
	RecentHistory       []Sale    `json:"recentHistory"`
}

type Listing struct {
	PricePerUnit int    `json:"pricePerUnit"`
	Quantity     int    `json:"quantity"`
	HQ           bool   `json:"hq"`
	WorldName    string `json:"worldName,omitempty"`
	WorldID      int    `json:"worldID,omitempty"`
}

type Sale struct {
	PricePerUnit int   `json:"pricePerUnit"`
	Quantity     int   `json:"quantity"`
	HQ           bool  `json:"hq"`
	Timestamp    int64 `json:"timestamp"`
}

// MultiItemResponse is the Universalis v2 response shape for multi-item queries.
// Keys in Items are item IDs as strings.
type MultiItemResponse struct {
	Items           map[string]CurrentResponse `json:"items"`
	UnresolvedItems []int                      `json:"unresolvedItems"`
}

// DataCenter represents a Universalis-recognised data center.
type DataCenter struct {
	Name   string `json:"name"`
	Region string `json:"region"`
	Worlds []int  `json:"worlds"`
}
