package developmentmanager

import "testing"

func TestSeedBusinessData(t *testing.T) {
	projectKeys := make(map[string]bool, len(seedProjects))
	for _, p := range seedProjects {
		projectKeys[p.Key] = true
	}

	requirements := make(map[string]bool)
	for _, r := range seedRequirements {
		requirements[r.Key+"|"+r.Title] = true
	}

	milestones := make(map[string]bool)
	for _, m := range seedBusinessMilestones {
		if !projectKeys[m.Key] {
			t.Errorf("里程碑归属项目未登记：%s", m.Key)
		}
		if m.Version == "" || m.Name == "" || m.Goal == "" {
			t.Errorf("里程碑版本/名称/目标不能为空：%+v", m)
		}
		if !ValidMilestoneStatuses[m.Status] {
			t.Errorf("里程碑状态非法：%s / %s", m.Version, m.Status)
		}
		if _, err := parseDate(m.StartDate); err != nil {
			t.Errorf("里程碑开始日期非法：%s / %s", m.Version, m.StartDate)
		}
		if _, err := parseDate(m.TargetDate); err != nil {
			t.Errorf("里程碑目标日期非法：%s / %s", m.Version, m.TargetDate)
		}
		key := m.Key + "|" + m.Version
		if milestones[key] {
			t.Errorf("里程碑重复：%s", key)
		}
		milestones[key] = true
	}

	iterations := make(map[string]bool)
	for _, it := range seedBusinessIterations {
		if !projectKeys[it.Key] {
			t.Errorf("迭代归属项目未登记：%s", it.Key)
		}
		if !milestones[it.Key+"|"+it.Milestone] {
			t.Errorf("迭代里程碑未登记：%s / %s", it.Key, it.Milestone)
		}
		if it.Name == "" || it.Goal == "" {
			t.Errorf("迭代名称/目标不能为空：%+v", it)
		}
		if !ValidIterationStatuses[it.Status] {
			t.Errorf("迭代状态非法：%s / %s", it.Name, it.Status)
		}
		key := it.Key + "|" + it.Name
		if iterations[key] {
			t.Errorf("迭代重复：%s", key)
		}
		iterations[key] = true
	}

	tasks := make(map[string]bool)
	for _, task := range seedBusinessTasks {
		if !projectKeys[task.Key] {
			t.Errorf("任务归属项目未登记：%s / %s", task.Key, task.Code)
		}
		if !hasProjectMilestone(milestones, task.Key) {
			t.Errorf("任务所属项目没有里程碑：%s / %s", task.Key, task.Code)
		}
		if task.Code == "" || task.Title == "" || task.Description == "" {
			t.Errorf("任务编号/标题/描述不能为空：%+v", task)
		}
		if !ValidTaskTypes[task.Type] {
			t.Errorf("任务类型非法：%s / %s", task.Code, task.Type)
		}
		if !ValidTaskStatuses[task.Status] {
			t.Errorf("任务状态非法：%s / %s", task.Code, task.Status)
		}
		if !ValidRequirementPriorities[task.Priority] {
			t.Errorf("任务优先级非法：%s / %s", task.Code, task.Priority)
		}
		if task.EstimateDays <= 0 {
			t.Errorf("任务工时应大于 0：%s", task.Code)
		}
		if _, err := parseDate(task.StartDate); err != nil {
			t.Errorf("任务开始日期非法：%s / %s", task.Code, task.StartDate)
		}
		if _, err := parseDate(task.DueDate); err != nil {
			t.Errorf("任务截止日期非法：%s / %s", task.Code, task.DueDate)
		}
		if task.Requirement != "" && !requirements[task.Key+"|"+task.Requirement] {
			t.Errorf("任务关联需求未登记：%s / %s", task.Code, task.Requirement)
		}
		key := task.Key + "|" + task.Code
		if tasks[key] {
			t.Errorf("任务编号重复：%s", key)
		}
		tasks[key] = true
	}

	for _, task := range seedBusinessTasks {
		for _, dep := range task.DependsOn {
			if dep == task.Code {
				t.Errorf("任务不能依赖自身：%s", task.Code)
				continue
			}
			if !tasks[task.Key+"|"+dep] {
				t.Errorf("任务依赖不存在：%s -> %s", task.Code, dep)
			}
		}
	}

	if err := checkTaskDAG(seedBusinessTasks); err != nil {
		t.Errorf("任务依赖存在环：%v", err)
	}

	risks := make(map[string]bool)
	for _, risk := range seedBusinessRisks {
		if !projectKeys[risk.Key] {
			t.Errorf("风险归属项目未登记：%s", risk.Key)
		}
		if !milestones[risk.Key+"|"+risk.Milestone] {
			t.Errorf("风险里程碑未登记：%s / %s", risk.Key, risk.Milestone)
		}
		if risk.Title == "" || risk.Description == "" || risk.Mitigation == "" {
			t.Errorf("风险标题/描述/缓解措施不能为空：%+v", risk)
		}
		if !ValidRiskProbability[risk.Probability] {
			t.Errorf("风险概率非法：%s / %s", risk.Title, risk.Probability)
		}
		if !ValidRiskImpact[risk.Impact] {
			t.Errorf("风险影响非法：%s / %s", risk.Title, risk.Impact)
		}
		if !ValidRiskLevels[risk.Level] {
			t.Errorf("风险等级非法：%s / %s", risk.Title, risk.Level)
		}
		if !ValidRiskStatuses[risk.Status] {
			t.Errorf("风险状态非法：%s / %s", risk.Title, risk.Status)
		}
		key := risk.Key + "|" + risk.Title
		if risks[key] {
			t.Errorf("风险重复：%s", key)
		}
		risks[key] = true
	}

	if len(seedBusinessTasks) != 54 {
		t.Errorf("业务任务应为 54 个，实际 %d", len(seedBusinessTasks))
	}
	if len(seedBusinessMilestones) != 4 {
		t.Errorf("业务里程碑应为 4 个，实际 %d", len(seedBusinessMilestones))
	}
	if len(seedBusinessRisks) != 14 {
		t.Errorf("业务风险应为 14 个，实际 %d", len(seedBusinessRisks))
	}
}

func hasProjectMilestone(milestones map[string]bool, key string) bool {
	for k := range milestones {
		if len(k) > len(key) && k[:len(key)+1] == key+"|" {
			return true
		}
	}
	return false
}

func checkTaskDAG(tasks []seedBusinessTask) error {
	edges := make(map[string][]string)
	for _, task := range tasks {
		edges[task.Key+"|"+task.Code] = nil
		for _, dep := range task.DependsOn {
			edges[task.Key+"|"+task.Code] = append(edges[task.Key+"|"+task.Code], task.Key+"|"+dep)
		}
	}
	const (
		white = 0
		gray  = 1
		black = 2
	)
	colors := make(map[string]int, len(edges))
	var visit func(string) error
	visit = func(node string) error {
		switch colors[node] {
		case gray:
			return errCycle
		case black:
			return nil
		}
		colors[node] = gray
		for _, next := range edges[node] {
			if err := visit(next); err != nil {
				return err
			}
		}
		colors[node] = black
		return nil
	}
	for node := range edges {
		if err := visit(node); err != nil {
			return err
		}
	}
	return nil
}

type cycleError struct{}

func (cycleError) Error() string { return "cycle" }

var errCycle = cycleError{}
