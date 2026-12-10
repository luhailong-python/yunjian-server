package domain

// 城建联机协议模型 V2（与客户端 ProtocolModels.cs 及 proto/yunjian/city.proto 严格对齐）

type LoginRequest struct {
	Account  string `json:"account"`
	Nickname string `json:"nickname"`
	Platform string `json:"platform"`
	AvatarID string `json:"avatarId,omitempty"`
}

type LoginResponse struct {
	Ok            bool   `json:"ok"`
	Error         string `json:"error,omitempty"`
	Token         string `json:"token,omitempty"`
	PlayerID      string `json:"playerId,omitempty"`
	Nickname      string `json:"nickname,omitempty"`
	AvatarID      string `json:"avatarId,omitempty"`
	WsURL         string `json:"wsUrl,omitempty"`
	DefenseURL    string `json:"defenseUrl,omitempty"`
	ServerVersion string `json:"serverVersion,omitempty"`
}

type CitySummary struct {
	CityID         string  `json:"cityId"`
	Name           string  `json:"name"`
	OwnerID        string  `json:"ownerId"`
	OwnerName      string  `json:"ownerName"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Population     int     `json:"population"`
	Treasury       int64   `json:"treasury"`
	OnlinePlayers  int     `json:"onlinePlayers"`
	BuildingCount  int     `json:"buildingCount"`
	MapX           float64 `json:"mapX"`
	MapY           float64 `json:"mapY"`
	ProsperityTier int     `json:"prosperityTier"`
	Honor          int     `json:"honor"`
	HasDisaster    bool    `json:"hasDisaster"`
	OpenBuild      bool    `json:"openBuild"`
	CharmCount     int     `json:"charmCount"`
	SharedThemeID  string  `json:"sharedThemeId,omitempty"`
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

type Coord struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type TileCell struct {
	X         int    `json:"x"`
	Y         int    `json:"y"`
	TerrainID string `json:"terrainId"`
	Elevation int    `json:"elevation"`
}

type ZoneCell struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	ZoneID string `json:"zoneId"`
}

type UndergroundCell struct {
	X       int    `json:"x"`
	Y       int    `json:"y"`
	AssetID string `json:"assetId"`
	Watered bool   `json:"watered"`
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
	Powered     bool   `json:"powered"`
	Watered     bool   `json:"watered"`
}

type BudgetPolicy struct {
	TaxResidential   int   `json:"taxResidential"`
	TaxCommercial    int   `json:"taxCommercial"`
	TaxIndustrial    int   `json:"taxIndustrial"`
	FundingServices  int   `json:"fundingServices"`
	FundingTransport int   `json:"fundingTransport"`
	BondDebt         int64 `json:"bondDebt"`
}

type DisasterInstance struct {
	DisasterID string `json:"disasterId"`
	Kind       string `json:"kind"` // fire | tornado
	X          int    `json:"x"`
	Y          int    `json:"y"`
	TTLTicks   int    `json:"ttlTicks"`
}

type NewsEvent struct {
	NewsID         string `json:"newsId"`
	Headline       string `json:"headline"`
	Body           string `json:"body"`
	IllustrationID string `json:"illustrationId"`
	CreatedAtUnix  int64  `json:"createdAtUnix"`
}

type CityStats struct {
	Treasury          int64        `json:"treasury"`
	Population        int          `json:"population"`
	PowerProduced     int          `json:"powerProduced"`
	PowerDemand       int          `json:"powerDemand"`
	WaterProduced     int          `json:"waterProduced"`
	WaterDemand       int          `json:"waterDemand"`
	GameYear          int          `json:"gameYear"`
	GameMonth         int          `json:"gameMonth"`
	OnlinePlayers     int          `json:"onlinePlayers"`
	ServerTick        int64        `json:"serverTick"`
	RciR              int          `json:"rciR"`
	RciC              int          `json:"rciC"`
	RciI              int          `json:"rciI"`
	LastTaxIncome     int64        `json:"lastTaxIncome"`
	LastUpkeepExpense int64        `json:"lastUpkeepExpense"`
	UnpoweredCount    int          `json:"unpoweredCount"`
	WateredTileCount  int          `json:"wateredTileCount"`
	ProsperousStreets int          `json:"prosperousStreets"`
	Budget            BudgetPolicy `json:"budget"`
	UnpoweredCoords   []Coord      `json:"unpoweredCoords"`
	WateredCoords     []Coord      `json:"wateredCoords"`
}

type CityMember struct {
	PlayerID string `json:"playerId"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"` // owner | builder | visitor
	AvatarID string `json:"avatarId"`
}

type OnlinePlayer struct {
	PlayerID string `json:"playerId"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"`
	AvatarID string `json:"avatarId"`
	CursorX  int    `json:"cursorX"`
	CursorY  int    `json:"cursorY"`
}

type CitySnapshot struct {
	SchemaVersion    int                `json:"schemaVersion,omitempty"`
	CityID           string             `json:"cityId"`
	Name             string             `json:"name"`
	OwnerID          string             `json:"ownerId"`
	OwnerName        string             `json:"ownerName"`
	Width            int                `json:"width"`
	Height           int                `json:"height"`
	Stats            CityStats          `json:"stats"`
	TerrainOverrides []TileCell         `json:"terrainOverrides"`
	Zones            []ZoneCell         `json:"zones"`
	Underground      []UndergroundCell  `json:"underground"`
	Buildings        []BuildingInstance `json:"buildings"`
	Disasters        []DisasterInstance `json:"disasters"`
	RecentNews       []NewsEvent        `json:"recentNews"`
	OpenBuild        bool               `json:"openBuild"`
	Members          []CityMember       `json:"members"`
	OnlineRoster     []OnlinePlayer     `json:"onlineRoster"`
	Honor               int                `json:"honor"`
	MapX                float64            `json:"mapX"`
	MapY                float64            `json:"mapY"`
	SettledMatches      []string           `json:"settledMatches,omitempty"`
	CharmCount          int                `json:"charmCount"`
	SharedThemeID       string             `json:"sharedThemeId,omitempty"`
	UnlockedLandmarks   []string           `json:"unlockedLandmarks,omitempty"`
	CompletedMilestones []string           `json:"completedMilestones,omitempty"`
	HasSocialAction     bool               `json:"hasSocialAction,omitempty"`
	HasDefenseVictory   bool               `json:"hasDefenseVictory,omitempty"`
	DefenseSynergy      CityDefenseSynergy `json:"defenseSynergy"`
	Milestones          []CityMilestone    `json:"milestones"`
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

type PlaceZonePayload struct {
	ZoneID string `json:"zoneId"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
}

type PlaceUndergroundPayload struct {
	Kind string `json:"kind"` // pipe | subway
	X    int    `json:"x"`
	Y    int    `json:"y"`
}

type EditTerrainPayload struct {
	Action string `json:"action"` // raise | lower | water | land
	X      int    `json:"x"`
	Y      int    `json:"y"`
}

type BulldozePayload struct {
	X           int  `json:"x"`
	Y           int  `json:"y"`
	Underground bool `json:"underground"`
}

type SetBudgetPayload struct {
	TaxResidential   int    `json:"taxResidential"`
	TaxCommercial    int    `json:"taxCommercial"`
	TaxIndustrial    int    `json:"taxIndustrial"`
	FundingServices  int    `json:"fundingServices"`
	FundingTransport int    `json:"fundingTransport"`
	BondAction       string `json:"bondAction"` // "" | "issue" | "repay"
}

type TriggerDisasterPayload struct {
	Kind string `json:"kind"` // fire | tornado
	X    int    `json:"x"`
	Y    int    `json:"y"`
}

type DispatchEmergencyPayload struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type BuildingRemovedPayload struct {
	InstanceID   string `json:"instanceId"`
	X            int    `json:"x"`
	Y            int    `json:"y"`
	OperatorName string `json:"operatorName"`
}

type BuildingsUpdatedPayload struct {
	Updated []BuildingInstance `json:"updated"`
}

type UndergroundUpdatedPayload struct {
	Updated []UndergroundCell `json:"updated"`
	Removed []Coord           `json:"removed"`
}

type DisastersUpdatedPayload struct {
	Disasters []DisasterInstance `json:"disasters"`
}

type TerrainUpdatedPayload struct {
	Tile TileCell `json:"tile"`
}

type ZoneUpdatedPayload struct {
	Zone    ZoneCell `json:"zone"`
	Removed bool     `json:"removed"`
}

type ChatPayload struct {
	SenderID   string `json:"senderId"`
	SenderName string `json:"senderName"`
	AvatarID   string `json:"avatarId,omitempty"`
	Text       string `json:"text"`
	SentAtUnix int64  `json:"sentAtUnix"`
}

type PresencePayload struct {
	OnlinePlayers int    `json:"onlinePlayers"`
	PlayerName    string `json:"playerName"`
	AvatarID      string `json:"avatarId,omitempty"`
	Action        string `json:"action"`
}

type SetMemberRolePayload struct {
	TargetPlayerID string `json:"targetPlayerId"`
	Role           string `json:"role"` // builder | visitor
}

type SetOpenBuildPayload struct {
	OpenBuild bool `json:"openBuild"`
}

type UpdateAvatarPayload struct {
	AvatarID string `json:"avatarId"`
}

type CursorMovePayload struct {
	PlayerID string `json:"playerId,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	AvatarID string `json:"avatarId,omitempty"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
}

type RosterUpdatedPayload struct {
	OpenBuild    bool           `json:"openBuild"`
	Members      []CityMember   `json:"members"`
	OnlineRoster []OnlinePlayer `json:"onlineRoster"`
}

type TradeOrder struct {
	OrderID        string `json:"orderId"`
	SellerCityID   string `json:"sellerCityId"`
	SellerCityName string `json:"sellerCityName"`
	SellerPlayerID string `json:"sellerPlayerId"`
	SellerName     string `json:"sellerName"`
	ResourceType   string `json:"resourceType"` // power | water | silver_pack
	Amount         int    `json:"amount"`
	PriceSilver    int64  `json:"priceSilver"`
	Status         string `json:"status"` // open | filled | cancelled
	CreatedAtUnix  int64  `json:"createdAtUnix"`
}

type CreateTradeOrderRequest struct {
	SellerCityID string `json:"sellerCityId"`
	ResourceType string `json:"resourceType"`
	Amount       int    `json:"amount"`
	PriceSilver  int64  `json:"priceSilver"`
}

type AcceptTradeOrderRequest struct {
	OrderID     string `json:"orderId"`
	BuyerCityID string `json:"buyerCityId"`
}

type CancelTradeOrderRequest struct {
	OrderID string `json:"orderId"`
}

type TradeOrderResponse struct {
	Ok    bool        `json:"ok"`
	Error string      `json:"error,omitempty"`
	Order *TradeOrder `json:"order,omitempty"`
}

type ListTradeOrdersResponse struct {
	Ok     bool         `json:"ok"`
	Error  string       `json:"error,omitempty"`
	Orders []TradeOrder `json:"orders"`
}

type RegionWorldResponse struct {
	Ok       bool          `json:"ok"`
	Error    string        `json:"error,omitempty"`
	Cities   []CitySummary `json:"cities"`
	Rankings []CitySummary `json:"rankings"`
	Orders   []TradeOrder  `json:"orders"`
}

type NeighborAidRequest struct {
	FromCityID   string `json:"fromCityId"`
	TargetCityID string `json:"targetCityId"`
	SilverGift   int64  `json:"silverGift"`
}

type NeighborAidResponse struct {
	Ok                bool   `json:"ok"`
	Error             string `json:"error,omitempty"`
	ExtinguishedCount int    `json:"extinguishedCount"`
	HonorGranted      int    `json:"honorGranted"`
	Message           string `json:"message,omitempty"`
}

type DefenseSettleRequest struct {
	MatchID      string `json:"matchId"`
	CityID       string `json:"cityId"`
	Mode         string `json:"mode"` // coop_wave | pvp_duel
	Victory      bool   `json:"victory"`
	WavesCleared int    `json:"wavesCleared"`
	RewardSilver int64  `json:"rewardSilver"`
	RewardHonor  int    `json:"rewardHonor"`
	Headline       string   `json:"headline"`
	ParticipantIDs []string `json:"participantIds,omitempty"`
	PuzzleID       string   `json:"puzzleId,omitempty"`
	IsPuzzleVerify bool     `json:"isPuzzleVerify,omitempty"`
	SpiritSpent    int      `json:"spiritSpent,omitempty"`
	Signature      string   `json:"signature"`
}

type DefenseSettleResponse struct {
	Ok         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
	Duplicate  bool   `json:"duplicate,omitempty"`
	NewHonor   int    `json:"newHonor,omitempty"`
	NewBalance int64  `json:"newBalance,omitempty"`
}

type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
