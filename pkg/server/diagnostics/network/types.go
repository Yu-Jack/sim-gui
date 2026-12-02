package network

type NetworkSummary struct {
	NodesTotal           int `json:"nodesTotal"`
	ClusterNetworksTotal int `json:"clusterNetworksTotal"`
	VlanConfigsTotal     int `json:"vlanConfigsTotal"`
	VlanStatusesTotal    int `json:"vlanStatusesTotal"`
	VlanStatusesNotReady int `json:"vlanStatusesNotReady"`
	NADsTotal            int `json:"nadsTotal"`
	NADsInvalid          int `json:"nadsInvalid"`
}

type ClusterNetworkInfo struct {
	Name        string `json:"name"`
	Ready       bool   `json:"ready"`
	Message     string `json:"message,omitempty"`
	Description string `json:"description,omitempty"`
}

type VlanConfigInfo struct {
	Name           string            `json:"name"`
	ClusterNetwork string            `json:"clusterNetwork"`
	NodeSelector   map[string]string `json:"nodeSelector,omitempty"`
	UplinkNICs     []string          `json:"uplinkNICs,omitempty"`
	BondMode       string            `json:"bondMode,omitempty"`
	MTU            int               `json:"mtu,omitempty"`
	Applied        bool              `json:"applied"`
	Message        string            `json:"message,omitempty"`
}

type VlanStatusInfo struct {
	Name           string `json:"name"`
	Node           string `json:"node"`
	ClusterNetwork string `json:"clusterNetwork"`
	VlanConfig     string `json:"vlanConfig,omitempty"`
	Ready          bool   `json:"ready"`
	Message        string `json:"message,omitempty"`
}

type NADInfo struct {
	Namespace      string `json:"namespace"`
	Name           string `json:"name"`
	ClusterNetwork string `json:"clusterNetwork,omitempty"`
	CNIType        string `json:"cniType,omitempty"`
	Bridge         string `json:"bridge,omitempty"`
	VlanID         *int   `json:"vlanID,omitempty"`
	ValidConfig    bool   `json:"validConfig"`
	Config         string `json:"config,omitempty"`
}

type NetworkDiagnosticsData struct {
	Summary         NetworkSummary       `json:"summary"`
	ClusterNetworks []ClusterNetworkInfo `json:"clusterNetworks"`
	VlanConfigs     []VlanConfigInfo     `json:"vlanConfigs"`
	VlanStatuses    []VlanStatusInfo     `json:"vlanStatuses"`
	NADs            []NADInfo            `json:"nads"`
}
