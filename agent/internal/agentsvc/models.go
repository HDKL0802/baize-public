package agentsvc

// 模型运行统计（雷达图数据源，m03608 方向④）。
// 每个模型通道一张六维雷达：完成率 / 平均步数 / 平均耗时 / token 用量 / 最近活跃 / 稳定性。
// 数据源：agentrt 运行记录 Meta.provider（loop.go 落库时写入）。

// ModelStat 一个通道的运行统计
type ModelStat struct {
	Provider   string  `json:"provider"`
	Runs       int     `json:"runs"`
	Done       int     `json:"done"`
	Failed     int     `json:"failed"`
	AvgSteps   float64 `json:"avgSteps"`
	AvgSeconds float64 `json:"avgSeconds"`
	Tokens     int64   `json:"tokens"`
	LastAt     int64   `json:"lastAt"`
}

// ModelStats 各通道统计（按 provider 聚合最近 500 次运行）
func (s *Service) ModelStats() []ModelStat {
	s.mu.RLock()
	runs := s.runs
	s.mu.RUnlock()
	if runs == nil {
		return nil
	}
	recs, err := runs.Runs(500)
	if err != nil {
		return nil
	}
	type agg struct {
		runs, done, failed int
		stepsSum, secsSum  float64
		tokens              int64
		last                int64
	}
	byProvider := map[string]*agg{}
	order := []string{}
	for _, r := range recs {
		name := ""
		if r.Meta != nil {
			if v, ok := r.Meta["provider"].(string); ok {
				name = v
			}
		}
		if name == "" {
			name = "（未知）"
		}
		a := byProvider[name]
		if a == nil {
			a = &agg{}
			byProvider[name] = a
			order = append(order, name)
		}
		a.runs++
		if r.Status == "done" {
			a.done++
		} else if r.Status == "failed" {
			a.failed++
		}
		a.stepsSum += float64(r.Steps)
		secs := float64(r.FinishedAt-r.StartedAt) / 1000.0
		if r.FinishedAt > 0 && r.StartedAt > 0 {
			a.secsSum += secs
		}
		a.tokens += int64(r.PromptTokens + r.OutTokens)
		if r.FinishedAt > a.last {
			a.last = r.FinishedAt
		}
	}
	out := make([]ModelStat, 0, len(order))
	for _, name := range order {
		a := byProvider[name]
		st := ModelStat{
			Provider: name,
			Runs:     a.runs,
			Done:     a.done,
			Failed:   a.failed,
			AvgSteps: safeDiv(a.stepsSum, float64(a.runs)),
			AvgSeconds: safeDiv(a.secsSum, float64(a.runs)),
			Tokens:   a.tokens,
			LastAt:   a.last,
		}
		out = append(out, st)
	}
	return out
}

func safeDiv(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b
}