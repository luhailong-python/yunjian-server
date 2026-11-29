package domain

// 城建联机协议模型（字段名与客户端 ProtocolModels.cs 及 proto/yunjian/city.proto 严格对齐）

type LoginRequest struct {
	Account  string `json:"account"`
	Nickname string `json:"nickname"`
	Platform string `json:"platform"`
}

type LoginResponse struct {
	Ok            bool   `json:"ok"`
	Error         string `json:"error,omitempty"`
	Token         string `json:"token,omitempty"`
	PlayerID      string `json:"playerId,omitempty"`
	Nickname      string `json:"nickname,omitempty"`
	WsURL         string `json:"wsUrl,omitempty"`
	ServerVersion string `json:"serverVersion,omitempty"`
}

type CitySummary struct {
	CityID        string `json:"cityId"`
	Name          string `json:"name"`
	OwnerID       string `json:"ownerId"`
	OwnerName     string `json:"ownerName"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Population    int    `json:"population"`
	Treasury      int64  `json:"treasury"`
	OnlinePlayers int    `json:"onlinePlayers"`
	BuildingCount int    `json:"buildingCount"`
}

type ListCitiesResponse struct {
	Ok     bool          `json:"ok"`
	Error  string        `json:"error,omitempty"`
	Cities []CitySummary `json:"cities"`
}

type CreateCityRequest struct {
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type CreateCityResponse struct {
	Ok    bool         `json:"ok"`
	Error string       `json:"error,omitempty"`
	City  *CitySummary `json:"city,omitempty"`
}

type TileCell struct {
	X         int    `json:"x"`
	Y         int    `json:"y"`
	TerrainID string `json:"terrainId"`
	Elevation int    `json:"elevation"`
}

type BuildingInstance struct {
	InstanceID  string `json:"instanceId"`
	AssetID     string `json:"assetId"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
	W           int    `json:"w"`
	H           int    `json:"h"`
	OwnerID     string `json:"ownerId"`
	OwnerName   string `json:"ownerName"`
	BuiltAtUnix int64  `json:"builtAtUnix"`
}

type CityStats struct {
	Treasury      int64 `json:"treasury"`
	Population    int   `json:"population"`
	PowerProduced int   `json:"powerProduced"`
	PowerDemand   int   `json:"powerDemand"`
	WaterProduced int   `json:"waterProduced"`
	WaterDemand   int   `json:"waterDemand"`
	GameYear      int   `json:"gameYear"`
	GameMonth     int   `json:"gameMonth"`
	OnlinePlayers int   `json:"onlinePlayers"`
	ServerTick    int64 `json:"serverTick"`
}

type CitySnapshot struct {
	CityID           string             `json:"cityId"`
	Name             string             `json:"name"`
	OwnerID          string             `json:"ownerId"`
	OwnerName        string             `json:"ownerName"`
	Width            int                `json:"width"`
	Height           int                `json:"height"`
	Stats            CityStats          `json:"stats"`
	TerrainOverrides []TileCell         `json:"terrainOverrides"`
	Buildings        []BuildingInstance `json:"buildings"`
}

type WsEnvelope struct {
	Type        string `json:"type"`
	Seq         int64  `json:"seq"`
	CityID      string `json:"cityId"`
	PayloadJSON string `json:"payloadJson"`
}

type JoinCityPayload struct {
	Token  string `json:"token"`
	CityID string `json:"cityId"`
}

type PlaceBuildingPayload struct {
	AssetID string `json:"assetId"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
}

type BulldozePayload struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type BuildingRemovedPayload struct {
	InstanceID   string `json:"instanceId"`
	X            int    `json:"x"`
	Y            int    `json:"y"`
	OperatorName string `json:"operatorName"`
}

type ChatPayload struct {
	SenderID   string `json:"senderId"`
	SenderName string `json:"senderName"`
	Text       string `json:"text"`
	SentAtUnix int64  `json:"sentAtUnix"`
}

type PresencePayload struct {
	OnlinePlayers int    `json:"onlinePlayers"`
	PlayerName    string `json:"playerName"`
	Action        string `json:"action"`
}

type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
