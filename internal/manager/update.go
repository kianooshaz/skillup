package manager

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/lock"
	"github.com/kianooshaz/skillup/internal/skill"
	"github.com/kianooshaz/skillup/internal/source"
)

type lockedSkill struct {
	Name         string
	Entry        lock.LocalSkillLockEntry
	GlobalEntry  lock.SkillLockEntry
	IsGlobalLock bool
}

func (l lockedSkill) baseInput(cwd string) (string, string) {
	sourceURL := l.Entry.SourceUrl
	label := l.Entry.Source
	ref := l.Entry.Ref
	sourceType := l.Entry.SourceType
	skillPath := l.Entry.SkillPath
	skillName := l.Entry.SkillName
	installMode := l.Entry.InstallMode
	hash := l.Entry.ComputedHash
	if l.IsGlobalLock {
		sourceURL = l.GlobalEntry.SourceUrl
		label = l.GlobalEntry.Source
		ref = l.GlobalEntry.Ref
		sourceType = l.GlobalEntry.SourceType
		skillPath = l.GlobalEntry.SkillPath
		skillName = l.GlobalEntry.SkillName
		installMode = l.GlobalEntry.InstallMode
		hash = l.GlobalEntry.SkillFolderHash
	}
	base := sourceURL
	if base == "" || sourceType == source.TypeLocal {
		base = label
	}
	if sourceType == source.TypeLocal && base != "" && !strings.HasPrefix(base, "/") && !strings.HasPrefix(base, "~") {
		// ReadLocalLock already normalizes relative local paths, but be safe.
		base = cwd + string(os.PathSeparator) + base
	}
	key := base + "|" + ref
	_ = skillPath
	_ = skillName
	_ = installMode
	_ = hash
	return base, key
}

func (l lockedSkill) fetchSkill() string {
	if l.IsGlobalLock {
		return l.GlobalEntry.SkillName
	}
	return l.Entry.SkillName
}

func (l lockedSkill) relPath() string {
	if l.IsGlobalLock {
		return l.GlobalEntry.SkillPath
	}
	return l.Entry.SkillPath
}

func (l lockedSkill) lockHash() string {
	if l.IsGlobalLock {
		return l.GlobalEntry.SkillFolderHash
	}
	return l.Entry.ComputedHash
}

func (l lockedSkill) installMode() string {
	if l.IsGlobalLock {
		return l.GlobalEntry.InstallMode
	}
	return l.Entry.InstallMode
}

func (l lockedSkill) ref() string {
	if l.IsGlobalLock {
		return l.GlobalEntry.Ref
	}
	return l.Entry.Ref
}

func loadLockedSkills(global bool, cwd string) ([]lockedSkill, error) {
	var out []lockedSkill
	if global {
		lockFile, err := lock.ReadSkillLock()
		if err != nil {
			return nil, err
		}
		for name, entry := range lockFile.Skills {
			out = append(out, lockedSkill{Name: name, GlobalEntry: entry, IsGlobalLock: true})
		}
		return out, nil
	}
	lockFile, err := lock.ReadLocalLock(cwd)
	if err != nil {
		return nil, err
	}
	for name, entry := range lockFile.Skills {
		out = append(out, lockedSkill{Name: name, Entry: entry})
	}
	return out, nil
}

// CheckOptions configures update checks.
type CheckOptions struct {
	Global bool
	Cwd    string
}

// ProgressFunc receives progress updates during background work.
type ProgressFunc func(stage, item string, done, total int)

// CheckUpdates inspects every installed skill against its recorded source.
func CheckUpdates(ctx context.Context, opts CheckOptions, onProgress ProgressFunc) ([]skill.InstalledSkill, error) {
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	installed, err := skill.ListInstalled(skill.ListOptions{Global: opts.Global, Cwd: cwd})
	if err != nil {
		return nil, err
	}
	locked, err := loadLockedSkills(opts.Global, cwd)
	if err != nil {
		return installed, nil
	}
	byName := map[string]lockedSkill{}
	for _, l := range locked {
		byName[agent.SanitizeName(l.Name)] = l
	}
	// Group locked skills by source so each source is fetched once.
	type group struct {
		base string
		ref  string
		ls   []lockedSkill
	}
	groups := map[string]*group{}
	for _, s := range installed {
		l, ok := byName[s.Name]
		if !ok {
			s.UpdateChecked = true
			continue
		}
		base, key := l.baseInput(cwd)
		g, ok := groups[key]
		if !ok {
			g = &group{base: base, ref: l.ref()}
			groups[key] = g
		}
		g.ls = append(g.ls, l)
	}
	total := len(installed)
	done := 0
	index := map[string]*skill.InstalledSkill{}
	for i := range installed {
		index[installed[i].Name] = &installed[i]
	}
	type outcome struct {
		name    string
		fetched []source.FetchedSkill
		err     error
		commit  string
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var outcomes []outcome
	for _, g := range groups {
		g := g
		wg.Add(1)
		go func() {
			defer wg.Done()
			base := g.base
			parsed, err := source.ParseSource(base, cwd)
			if err == nil {
				parsed.Ref = g.ref
			}
			var fetched *source.FetchedSource
			if err == nil {
				if onProgress != nil {
					onProgress("checking", base, done, total)
				}
				fetched, err = source.Fetch(ctx, parsed, true)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				for _, l := range g.ls {
					outcomes = append(outcomes, outcome{name: l.Name, err: err})
				}
				return
			}
			defer fetched.Cleanup()
			commit := fetched.Ref
			if fetched.Commit != "" {
				commit = fetched.Commit
			}
			for _, l := range g.ls {
				fs, ok := matchFetchedSkill(fetched.Skills, l)
				if !ok {
					outcomes = append(outcomes, outcome{name: l.Name, err: fmt.Errorf("skill not found in source")})
					continue
				}
				outcomes = append(outcomes, outcome{name: l.Name, fetched: []source.FetchedSkill{fs}, commit: commit})
			}
		}()
	}
	wg.Wait()
	for _, o := range outcomes {
		done++
		s := index[agent.SanitizeName(o.name)]
		if s == nil {
			s = index[o.name]
		}
		if s == nil {
			continue
		}
		s.UpdateChecked = true
		if o.err != nil {
			s.UpdateError = o.err.Error()
			continue
		}
		for _, fs := range o.fetched {
			h, err := lock.ComputeSkillFolderHash(fs.Dir)
			if err != nil {
				s.UpdateError = err.Error()
				continue
			}
			l := byName[s.Name]
			if s.Missing || h != l.lockHash() {
				s.UpdateAvailable = true
				s.LatestHash = h
				s.LatestRef = o.commit
			}
		}
	}
	if onProgress != nil {
		onProgress("done", "", total, total)
	}
	return installed, nil
}

func matchFetchedSkill(skills []source.FetchedSkill, l lockedSkill) (source.FetchedSkill, bool) {
	wantedName := l.fetchSkill()
	rel := l.relPath()
	for _, s := range skills {
		if rel != "" && s.RelPath == rel {
			return s, true
		}
	}
	if wantedName != "" {
		for _, s := range skills {
			if strings.EqualFold(s.Name, wantedName) || strings.EqualFold(s.Name, l.Name) {
				return s, true
			}
		}
	}
	for _, s := range skills {
		if strings.EqualFold(s.Name, l.Name) {
			return s, true
		}
	}
	if len(skills) == 1 {
		return skills[0], true
	}
	return source.FetchedSkill{}, false
}

// UpdateOptions configures updating selected skills.
type UpdateOptions struct {
	Global bool
	Cwd    string
	// Agents overrides the detected/installed agents when non-empty.
	Agents []agent.AgentType
	// Copy overrides the lock's recorded install mode when true.
	Copy bool
}

// UpdateResult reports the outcome for one updated skill.
type UpdateResult struct {
	Name string
	Err  error
}

// Update re-fetches and reinstalls the named skills.
func Update(ctx context.Context, names []string, opts UpdateOptions, onProgress ProgressFunc) []UpdateResult {
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if len(names) == 0 {
		return nil
	}
	installed, _ := skill.ListInstalled(skill.ListOptions{Global: opts.Global, Cwd: cwd})
	installedByName := map[string]skill.InstalledSkill{}
	for _, s := range installed {
		installedByName[s.Name] = s
	}
	locked, err := loadLockedSkills(opts.Global, cwd)
	if err != nil {
		return resultsWithErr(names, err)
	}
	lockedByName := map[string]lockedSkill{}
	for _, l := range locked {
		lockedByName[agent.SanitizeName(l.Name)] = l
	}
	type target struct {
		name string
		lock lockedSkill
	}
	type group struct {
		base string
		ref  string
		list []target
	}
	groups := map[string]*group{}
	var results []UpdateResult
	for _, raw := range names {
		name := agent.SanitizeName(raw)
		l, ok := lockedByName[name]
		if !ok {
			results = append(results, UpdateResult{Name: name, Err: fmt.Errorf("not tracked in lockfile")})
			continue
		}
		base, key := l.baseInput(cwd)
		g, ok := groups[key]
		if !ok {
			g = &group{base: base, ref: l.ref()}
			groups[key] = g
		}
		g.list = append(g.list, target{name: name, lock: l})
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := len(names)
	done := 0
	for _, g := range groups {
		g := g
		wg.Add(1)
		go func() {
			defer wg.Done()
			base := g.base
			parsed, perr := source.ParseSource(base, cwd)
			if perr == nil {
				parsed.Ref = g.ref
			}
			var fetched *source.FetchedSource
			if perr == nil {
				if onProgress != nil {
					onProgress("updating", base, done, total)
				}
				fetched, perr = source.Fetch(ctx, parsed, true)
			}
			if perr != nil {
				mu.Lock()
				for _, t := range g.list {
					results = append(results, UpdateResult{Name: t.name, Err: perr})
				}
				mu.Unlock()
				return
			}
			defer fetched.Cleanup()
			for _, t := range g.list {
				fs, ok := matchFetchedSkill(fetched.Skills, t.lock)
				if !ok {
					mu.Lock()
					results = append(results, UpdateResult{Name: t.name, Err: fmt.Errorf("skill not found in source")})
					mu.Unlock()
					continue
				}
				agents := opts.Agents
				if len(agents) == 0 {
					if existing, ok := installedByName[t.name]; ok && len(existing.Agents) > 0 {
						agents = existing.Agents
					}
				}
				copyMode := opts.Copy || t.lock.installMode() == "copy"
				// Install directly using a single-skill fetched wrapper.
				single := &source.FetchedSource{
					Source:  fetched.Source,
					TempDir: fetched.TempDir,
					Commit:  fetched.Commit,
					Ref:     fetched.Ref,
					Skills:  []source.FetchedSkill{fs},
					Digest:  fetched.Digest,
				}
				rename := ""
				if t.name != agent.SanitizeName(fs.Name) {
					rename = t.name
				}
				res := InstallFetched(ctx, single, InstallOptions{
					Global: opts.Global,
					Cwd:    cwd,
					Agents: agents,
					Copy:   copyMode,
					Rename: rename,
				})
				mu.Lock()
				done++
				if onProgress != nil {
					onProgress("updating", t.name, done, total)
				}
				if len(res) > 0 {
					results = append(results, UpdateResult{Name: res[0].Name, Err: res[0].Err})
				} else {
					results = append(results, UpdateResult{Name: t.name})
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return results
}

func resultsWithErr(names []string, err error) []UpdateResult {
	out := make([]UpdateResult, 0, len(names))
	for _, n := range names {
		out = append(out, UpdateResult{Name: n, Err: err})
	}
	return out
}

// Restore reinstalls every skill recorded in the scope's lockfile.
func Restore(ctx context.Context, opts UpdateOptions, onProgress ProgressFunc) []UpdateResult {
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	locked, err := loadLockedSkills(opts.Global, cwd)
	if err != nil {
		return []UpdateResult{{Err: err}}
	}
	names := make([]string, 0, len(locked))
	for _, l := range locked {
		names = append(names, l.Name)
	}
	if len(names) == 0 {
		return nil
	}
	return Update(ctx, names, opts, onProgress)
}
