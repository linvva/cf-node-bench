package model

import "time"

type AddressType string

const AddressIPv4 AddressType = "ipv4"
const AddressDomain AddressType = "domain"

type Mode string

const (
	ModeTCPHTTPS Mode = "tcp_https"
	ModeH3       Mode = "h3"
)

func NormalizeMode(mode Mode) Mode {
	if mode == "" {
		return ModeTCPHTTPS
	}
	return mode
}

type Candidate struct {
	AddressType AddressType `json:"addressType"`
	IP          string      `json:"ip"`
	Host        string      `json:"host,omitempty"`
	Port        int         `json:"port"`
	Country     string      `json:"country,omitempty"`
	SourceID    string      `json:"sourceId,omitempty"`
}

type PinnedNode struct {
	Mode      Mode      `json:"mode"`
	Candidate Candidate `json:"candidate"`
}

func (c Candidate) Address() string {
	if c.AddressType == AddressDomain {
		return c.Host
	}
	return c.IP
}

func (c Candidate) Key() string { return c.Address() + ":" + itoa(c.Port) }

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [10]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[i:])
}

type FailureReason string

const (
	FailureInvalidIP            FailureReason = "invalid_ip"
	FailureInvalidPort          FailureReason = "invalid_port"
	FailureInvalidTag           FailureReason = "invalid_tag"
	FailurePortFiltered         FailureReason = "port_filtered"
	FailureCountryFiltered      FailureReason = "country_filtered"
	FailureDNS                  FailureReason = "dns"
	FailureTCP                  FailureReason = "tcp"
	FailureTLS                  FailureReason = "tls"
	FailureTLSHandshakeTimeout  FailureReason = "tls_timeout"
	FailureTimeout              FailureReason = "timeout"
	FailureHTTPStatus           FailureReason = "http_status"
	FailureCancelled            FailureReason = "cancelled"
	FailureDownload             FailureReason = "download"
	FailureBandwidthBelowMin    FailureReason = "bandwidth_below_minimum"
	FailureQUIC                 FailureReason = "quic"
	FailureQUICHandshakeTimeout FailureReason = "quic_timeout"
	FailureProtocol             FailureReason = "protocol"
)

type ProbeStats struct {
	Attempts    int                   `json:"attempts"`
	Skipped     int                   `json:"skipped,omitempty"`
	Successes   int                   `json:"successes"`
	SuccessRate float64               `json:"successRate"`
	AverageMS   float64               `json:"averageMs"`
	P50MS       float64               `json:"p50Ms"`
	P95MS       float64               `json:"p95Ms"`
	JitterMS    float64               `json:"jitterMs"`
	Failures    map[FailureReason]int `json:"failures"`
	SamplesMS   []float64             `json:"samplesMs,omitempty"`
}

type BandwidthStats struct {
	Bytes      int64         `json:"bytes"`
	TTFBMS     float64       `json:"ttfbMs"`
	DurationMS float64       `json:"durationMs"`
	Mbps       float64       `json:"mbps"`
	Failure    FailureReason `json:"failure,omitempty"`
}

type ScoreParts struct {
	QUIC        float64 `json:"quic,omitempty"`
	HTTP3       float64 `json:"http3,omitempty"`
	TCP         float64 `json:"tcp"`
	HTTPS       float64 `json:"https"`
	Jitter      float64 `json:"jitter"`
	Reliability float64 `json:"reliability"`
	Bandwidth   float64 `json:"bandwidth"`
}

type ScoreWeights struct {
	Connection  int `json:"connection,omitempty"`
	HTTP        int `json:"http,omitempty"`
	QUIC        int `json:"quic,omitempty"`
	HTTP3       int `json:"http3,omitempty"`
	TCP         int `json:"tcp"`
	HTTPS       int `json:"https"`
	Jitter      int `json:"jitter"`
	Reliability int `json:"reliability"`
	Bandwidth   int `json:"bandwidth"`
}

type ProbeResult struct {
	Pinned     bool             `json:"pinned,omitempty"`
	Mode       Mode             `json:"mode,omitempty"`
	QUIC       ProbeStats       `json:"quic"`
	HTTP3      ProbeStats       `json:"http3"`
	ResolvedAt time.Time        `json:"resolvedAt,omitempty"`
	RetestedAt time.Time        `json:"retestedAt,omitzero"`
	Endpoints  []EndpointResult `json:"endpoints,omitempty"`
	Candidate  Candidate        `json:"candidate"`
	TCP        ProbeStats       `json:"tcp"`
	HTTPS      ProbeStats       `json:"https"`
	Bandwidth  BandwidthStats   `json:"bandwidth"`
	Score      float64          `json:"score"`
	Parts      ScoreParts       `json:"parts"`
	Status     string           `json:"status"`
}

type EndpointResult struct {
	IP        string         `json:"ip"`
	QUIC      ProbeStats     `json:"quic"`
	HTTP3     ProbeStats     `json:"http3"`
	Bandwidth BandwidthStats `json:"bandwidth"`
}

type NodeTestState string

const (
	NodeTestRunning     NodeTestState = "running"
	NodeTestPassed      NodeTestState = "passed"
	NodeTestFailed      NodeTestState = "failed"
	NodeTestInterrupted NodeTestState = "interrupted"
)

type NodeTestTarget struct {
	Candidate     Candidate
	EndpointCount int
}

// NodeTest is a session-only measurement. An HTTP/3 endpoint can serve several logical nodes.
type NodeTest struct {
	ID           uint64
	Stage        string
	Candidate    Candidate
	Nodes        []NodeTestTarget
	ResolvedIPs  []string
	State        NodeTestState
	StartedAt    time.Time
	FinishedAt   time.Time
	Reused       bool
	SampleTarget int
	Stats        ProbeStats
	Connection   ProbeStats
	Request      ProbeStats
	Bandwidth    BandwidthStats
	RecentMbps   *float64
	MaxBytes     int64
	MinSuccess   float64
	MinMbps      float64
	Failures     map[FailureReason]int
}

type StageProgress struct {
	Failures          map[FailureReason]int `json:"failures,omitempty"`
	Selected          *int                  `json:"selected,omitempty"`
	Queue             *StageQueue           `json:"queue,omitempty"`
	Name              string                `json:"name"`
	Input             int                   `json:"input"`
	Passed            int                   `json:"passed"`
	Failed            int                   `json:"failed"`
	AttemptsCompleted int                   `json:"attemptsCompleted,omitempty"`
	AttemptsSkipped   int                   `json:"attemptsSkipped,omitempty"`
	AttemptsTotal     int                   `json:"attemptsTotal,omitempty"`
	DurationMS        int64                 `json:"durationMs"`
	State             string                `json:"state"`
	MeasuredAt        time.Time             `json:"measuredAt,omitempty"`
}

// StageQueue describes fresh logical candidates; retained nodes are measured separately.
type StageQueue struct {
	Pool    int `json:"pool"`
	Target  int `json:"target"`
	Planned int `json:"planned"`
	Active  int `json:"active"`
	Pending int `json:"pending"`
	Passed  int `json:"passed"`
}

type RunProgress struct {
	NodeTests          []NodeTest            `json:"-"`
	DownloadCheck      *DownloadCheck        `json:"downloadCheck,omitempty"`
	WorkerHost         string                `json:"workerHost,omitempty"`
	AvailableResults   int                   `json:"availableResults,omitempty"`
	LocalFiles         bool                  `json:"localFiles,omitempty"`
	Mode               Mode                  `json:"mode,omitempty"`
	LogicalCandidates  int                   `json:"logicalCandidates,omitempty"`
	PhysicalCandidates int                   `json:"physicalCandidates,omitempty"`
	DownloadedBytes    int64                 `json:"downloadedBytes,omitempty"`
	RunID              string                `json:"runId"`
	State              string                `json:"state"`
	StartedAt          time.Time             `json:"startedAt"`
	Stages             []StageProgress       `json:"stages"`
	Failures           map[FailureReason]int `json:"failures"`
	Message            string                `json:"message,omitempty"`
	CheckpointWarning  string                `json:"checkpointWarning,omitempty"`
}

type RunSummary struct {
	NodeTests          []NodeTest            `json:"-"`
	BandwidthSaved     bool                  `json:"bandwidthSaved,omitempty"`
	Quick              bool                  `json:"quick,omitempty"`
	Stages             []StageProgress       `json:"stages,omitempty"`
	DownloadCheck      *DownloadCheck        `json:"downloadCheck,omitempty"`
	PartialResults     bool                  `json:"partialResults,omitempty"`
	LocalFiles         bool                  `json:"localFiles,omitempty"`
	Mode               Mode                  `json:"mode,omitempty"`
	WorkerHost         string                `json:"workerHost,omitempty"`
	LogicalCandidates  int                   `json:"logicalCandidates,omitempty"`
	PhysicalCandidates int                   `json:"physicalCandidates,omitempty"`
	DownloadedBytes    int64                 `json:"downloadedBytes,omitempty"`
	RunID              string                `json:"runId"`
	StartedAt          time.Time             `json:"startedAt"`
	FinishedAt         time.Time             `json:"finishedAt"`
	State              string                `json:"state"`
	Results            []ProbeResult         `json:"results"`
	Failures           map[FailureReason]int `json:"failures"`
	Publications       []PublicationResult   `json:"publications"`
	ScoreWeights       ScoreWeights          `json:"scoreWeights"`
	ParentRunID        string                `json:"parentRunId,omitempty"`
	StartStage         string                `json:"startStage,omitempty"`
	ReusedStages       []string              `json:"reusedStages,omitempty"`
	CheckpointWarning  string                `json:"checkpointWarning,omitempty"`
}

type DownloadCheck struct {
	Host     string                `json:"host"`
	Sampled  int                   `json:"sampled"`
	Passed   int                   `json:"passed"`
	Failures map[FailureReason]int `json:"failures"`
}

type PublicationResult struct {
	Target     string    `json:"target"`
	State      string    `json:"state"`
	Items      int       `json:"items"`
	Eligible   int       `json:"eligible,omitempty"`
	Skipped    int       `json:"skipped,omitempty"`
	RecordType string    `json:"recordType,omitempty"`
	URL        string    `json:"url,omitempty"`
	Message    string    `json:"message,omitempty"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt,omitempty"`
}

// ForMode projects shared weights onto the measured protocol; legacy history stays readable.
func (w ScoreWeights) ForMode(mode Mode) ScoreWeights {
	if w.Connection != 0 || w.HTTP != 0 {
		w.TCP, w.HTTPS, w.QUIC, w.HTTP3 = 0, 0, 0, 0
		if mode == ModeH3 {
			w.QUIC, w.HTTP3 = w.Connection, w.HTTP
		} else {
			w.TCP, w.HTTPS = w.Connection, w.HTTP
		}
	}
	return w
}
