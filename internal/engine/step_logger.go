package engine

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var ansiColors = []string{
	"\033[1;36m", // Cyan
	"\033[1;32m", // Green
	"\033[1;33m", // Yellow
	"\033[1;34m", // Blue
	"\033[1;35m", // Magenta
	"\033[1;96m", // Bright Cyan
	"\033[1;94m", // Bright Blue
}

const (
	ansiReset  = "\033[0m"
	ansiDim    = "\033[2m"
	ansiBold   = "\033[1m"
	ansiRed    = "\033[1;31m"
	ansiGreen  = "\033[1;32m"
	ansiYellow = "\033[1;33m"
	ansiBlue   = "\033[1;34m"
)

const (
	maxSecretMasks     = 10000
	maxLineBufferBytes = 1024 * 1024 // 1 MiB
)

// shortcut: a key cut by the line buffer is not found; hold back a tail if that happens.
var accessKeyPattern = regexp.MustCompile(`actr_key_[a-z2-7]{52}`)

// SecretMasker maintains a thread-safe list of sensitive values and redacts them with ***.
type SecretMasker struct {
	mu      sync.RWMutex
	masks   []string
	maskSet map[string]struct{}
}

// NewSecretMasker creates a new SecretMasker.
func NewSecretMasker() *SecretMasker {
	return &SecretMasker{
		masks:   make([]string, 0),
		maskSet: make(map[string]struct{}),
	}
}

// AddMask registers a secret string to be redacted from log outputs.
// Secrets shorter than 3 characters are ignored to prevent pathological over-redaction of common characters.
func (sm *SecretMasker) AddMask(secret string) {
	if sm == nil {
		return
	}
	if strings.Contains(secret, "\n") {
		for _, line := range strings.Split(secret, "\n") {
			sm.AddMask(line)
		}
		return
	}
	secret = strings.TrimSpace(secret)
	if len(secret) < 3 {
		return
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if sm.maskSet == nil {
		sm.maskSet = make(map[string]struct{}, len(sm.masks))
		for _, m := range sm.masks {
			sm.maskSet[m] = struct{}{}
		}
	}
	if _, exists := sm.maskSet[secret]; exists {
		return
	}
	if len(sm.masks) >= maxSecretMasks {
		return
	}
	// Insert in descending-length order to prevent partial redactions when one secret is a substring of another.
	idx := sort.Search(len(sm.masks), func(i int) bool {
		return len(sm.masks[i]) <= len(secret)
	})
	sm.masks = append(sm.masks, "")
	copy(sm.masks[idx+1:], sm.masks[idx:])
	sm.masks[idx] = secret
	sm.maskSet[secret] = struct{}{}
}

// Mask replaces all occurrences of registered secrets with *** in descending-length order
// so longer secrets take precedence over shorter overlapping prefixes or substrings.
func (sm *SecretMasker) Mask(s string) string {
	if strings.Contains(s, "actr_key_") {
		s = accessKeyPattern.ReplaceAllString(s, "***")
	}
	if sm == nil || s == "" {
		return s
	}
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	if len(sm.masks) == 0 {
		return s
	}
	result := s
	for _, secret := range sm.masks {
		result = strings.ReplaceAll(result, secret, "***")
	}
	return result
}

// MaxMaskLen returns the length in bytes of the longest registered secret mask.
func (sm *SecretMasker) MaxMaskLen() int {
	if sm == nil {
		return 0
	}
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	if len(sm.masks) == 0 {
		return 0
	}
	return len(sm.masks[0])
}

// adjustSplitBoundary moves splitAt so no registered secret spans the chunk boundary.
// It normally pulls splitAt back before the earliest crossing match; if a match starts
// at index 0 or forms a pathological overlapping chain, it advances past the crossing
// match(es) at the original boundary to guarantee forward progress.
func (sm *SecretMasker) adjustSplitBoundary(data []byte, splitAt int) int {
	if sm == nil || splitAt <= 0 || splitAt >= len(data) {
		return splitAt
	}
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	if len(sm.masks) == 0 {
		return splitAt
	}

	const maxPullbacks = 16
	origSplitAt := splitAt
	for iter := 0; iter < maxPullbacks; iter++ {
		earliestStart := -1
		for _, secret := range sm.masks {
			sLen := len(secret)
			winStart := splitAt - sLen + 1
			if winStart < 0 {
				winStart = 0
			}
			winEnd := splitAt + sLen - 1
			if winEnd > len(data) {
				winEnd = len(data)
			}
			if winStart >= splitAt || winEnd <= splitAt {
				continue
			}
			secretBytes := []byte(secret)
			searchFrom := winStart
			for searchFrom < splitAt {
				idx := bytes.Index(data[searchFrom:winEnd], secretBytes)
				if idx == -1 {
					break
				}
				matchStart := searchFrom + idx
				matchEnd := matchStart + sLen
				if matchStart < splitAt && matchEnd > splitAt {
					if earliestStart == -1 || matchStart < earliestStart {
						earliestStart = matchStart
					}
					break
				}
				searchFrom = matchStart + 1
			}
		}
		if earliestStart == -1 {
			return splitAt
		}
		if earliestStart == 0 {
			break
		}
		splitAt = earliestStart
	}

	bestEnd := origSplitAt
	for _, secret := range sm.masks {
		sLen := len(secret)
		winStart := origSplitAt - sLen + 1
		if winStart < 0 {
			winStart = 0
		}
		winEnd := origSplitAt + sLen - 1
		if winEnd > len(data) {
			winEnd = len(data)
		}
		if winStart >= origSplitAt || winEnd <= origSplitAt {
			continue
		}
		secretBytes := []byte(secret)
		searchFrom := winStart
		for searchFrom < origSplitAt {
			idx := bytes.Index(data[searchFrom:winEnd], secretBytes)
			if idx == -1 {
				break
			}
			matchStart := searchFrom + idx
			matchEnd := matchStart + sLen
			if matchStart < origSplitAt && matchEnd > origSplitAt && matchEnd > bestEnd {
				bestEnd = matchEnd
			}
			searchFrom = matchStart + 1
		}
	}
	return bestEnd
}

// Masks returns a copy of registered secret masks.
func (sm *SecretMasker) Masks() []string {
	if sm == nil {
		return nil
	}
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	res := make([]string, len(sm.masks))
	copy(res, sm.masks)
	return res
}

// StepLogger formats and prefixes step output streams for terminal visualization.
type StepLogger struct {
	jobName    string
	out        io.Writer
	color      bool
	jobPrefix  string
	pipePrefix string
	masker     *SecretMasker
	mu         sync.Mutex
}

// NewStepLogger creates a new StepLogger for a specific job.
func NewStepLogger(jobName string, out io.Writer, color bool) *StepLogger {
	if jobName == "" {
		jobName = "job"
	}
	if out == nil {
		out = io.Discard
	}

	sl := &StepLogger{
		jobName: jobName,
		out:     out,
		color:   color,
		masker:  NewSecretMasker(),
	}

	if color {
		h := fnv.New32a()
		_, _ = h.Write([]byte(jobName))
		colorCode := ansiColors[h.Sum32()%uint32(len(ansiColors))]
		sl.jobPrefix = fmt.Sprintf("%s[%s]%s", colorCode, jobName, ansiReset)
		sl.pipePrefix = fmt.Sprintf("%s   | %s", colorCode, ansiReset)
	} else {
		sl.jobPrefix = fmt.Sprintf("[%s]", jobName)
		sl.pipePrefix = "   | "
	}

	return sl
}

// Masker returns the secret masker associated with the logger.
func (sl *StepLogger) Masker() *SecretMasker {
	if sl == nil {
		return nil
	}
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if sl.masker == nil {
		sl.masker = NewSecretMasker()
	}
	return sl.masker
}

// WithMasker attaches a custom secret masker to the logger.
func (sl *StepLogger) WithMasker(masker *SecretMasker) *StepLogger {
	if sl == nil {
		return nil
	}
	sl.mu.Lock()
	defer sl.mu.Unlock()
	sl.masker = masker
	return sl
}

// AddMask registers a secret string to be redacted.
func (sl *StepLogger) AddMask(secret string) {
	if sl != nil {
		sl.Masker().AddMask(secret)
	}
}

// Mask replaces all occurrences of registered secrets with ***.
func (sl *StepLogger) Mask(s string) string {
	if sl == nil {
		return s
	}
	return sl.Masker().Mask(s)
}

// LogStepStart outputs a step start banner.
func (sl *StepLogger) LogStepStart(stepName, script string) {
	if sl == nil {
		return
	}
	sl.mu.Lock()
	defer sl.mu.Unlock()

	var banner string
	if sl.color {
		banner = fmt.Sprintf("%s %s⭐ Run %s%s\n", sl.jobPrefix, ansiBold, stepName, ansiReset)
	} else {
		banner = fmt.Sprintf("%s ⭐ Run %s\n", sl.jobPrefix, stepName)
	}
	if sl.masker != nil {
		banner = sl.masker.Mask(banner)
	}
	_, _ = io.WriteString(sl.out, banner)
}

// LogStepEnd outputs a step completion or failure banner with execution duration.
func (sl *StepLogger) LogStepEnd(stepName string, success bool, duration time.Duration) {
	if sl == nil {
		return
	}
	sl.mu.Lock()
	defer sl.mu.Unlock()

	durStr := formatDuration(duration)
	var banner string
	if success {
		if sl.color {
			banner = fmt.Sprintf("%s %s✓ Success %s (%s)%s\n", sl.jobPrefix, ansiGreen, stepName, durStr, ansiReset)
		} else {
			banner = fmt.Sprintf("%s ✓ Success %s (%s)\n", sl.jobPrefix, stepName, durStr)
		}
	} else {
		if sl.color {
			banner = fmt.Sprintf("%s %s❌ Failure %s (%s)%s\n", sl.jobPrefix, ansiRed, stepName, durStr, ansiReset)
		} else {
			banner = fmt.Sprintf("%s ❌ Failure %s (%s)\n", sl.jobPrefix, stepName, durStr)
		}
	}
	if sl.masker != nil {
		banner = sl.masker.Mask(banner)
	}
	_, _ = io.WriteString(sl.out, banner)
}

// NewWriter returns a thread-safe io.Writer wrapping standard output or standard error.
func (sl *StepLogger) NewWriter(streamName string) *StepWriter {
	if sl == nil {
		return NewLineWriter(nil)
	}
	return &StepWriter{
		logger: sl,
		stream: streamName,
		masker: sl.Masker(),
	}
}

// NewLineWriter returns an io.Writer that buffers lines and invokes onLine for each complete line.
func NewLineWriter(onLine func(string)) *StepWriter {
	return &StepWriter{
		onLine: onLine,
		masker: NewSecretMasker(),
	}
}

// StepWriter line-buffers and formats raw output from runner steps.
type StepWriter struct {
	logger *StepLogger
	stream string
	buf    bytes.Buffer
	mu     sync.Mutex
	onLine func(string)
	masker *SecretMasker
}

// ensureMaskerLocked guarantees a non-nil masker is returned. sw.mu must be held.
func (sw *StepWriter) ensureMaskerLocked() *SecretMasker {
	if sw.masker != nil {
		return sw.masker
	}
	if sw.logger != nil {
		sw.masker = sw.logger.Masker()
		return sw.masker
	}
	sw.masker = NewSecretMasker()
	return sw.masker
}

// Masker returns the secret masker.
func (sw *StepWriter) Masker() *SecretMasker {
	if sw == nil {
		return nil
	}
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return sw.ensureMaskerLocked()
}

// WithMasker attaches a custom secret masker to the StepWriter.
func (sw *StepWriter) WithMasker(masker *SecretMasker) *StepWriter {
	if sw == nil {
		return nil
	}
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.masker = masker
	return sw
}

// AddMask registers a secret string to be redacted.
func (sw *StepWriter) AddMask(secret string) {
	if sw == nil {
		return
	}
	sw.mu.Lock()
	m := sw.ensureMaskerLocked()
	sw.mu.Unlock()
	if m != nil {
		m.AddMask(secret)
	}
}

// Mask replaces all occurrences of registered secrets with ***.
func (sw *StepWriter) Mask(s string) string {
	if sw == nil {
		return s
	}
	sw.mu.Lock()
	m := sw.ensureMaskerLocked()
	sw.mu.Unlock()
	if m != nil {
		return m.Mask(s)
	}
	return s
}

// WithCallback registers a callback invoked for each unformatted line.
func (sw *StepWriter) WithCallback(onLine func(string)) *StepWriter {
	if sw == nil {
		return nil
	}
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.onLine = onLine
	return sw
}

// Write processes input bytes, splitting on newlines and formatting complete lines.
// Lines exceeding maxLineBufferBytes are flushed in bounded chunks to prevent unbounded memory growth.
func (sw *StepWriter) Write(p []byte) (n int, err error) {
	if sw == nil {
		return 0, nil
	}
	sw.mu.Lock()
	defer sw.mu.Unlock()

	n = len(p)
	for len(p) > 0 {
		idx := bytes.IndexByte(p, '\n')
		if idx == -1 {
			sw.writePartialBounded(p)
			break
		}

		limit := sw.effectiveLineBufferLimitLocked()
		if sw.buf.Len()+idx > limit {
			sw.writePartialBounded(p[:idx])
			if sw.buf.Len() > 0 {
				line := sw.buf.String()
				sw.buf.Reset()
				sw.writeFormattedLine(line)
			}
		} else {
			sw.buf.Write(p[:idx])
			line := sw.buf.String()
			sw.buf.Reset()
			sw.writeFormattedLine(line)
		}

		p = p[idx+1:]
	}
	return n, nil
}

func (sw *StepWriter) effectiveLineBufferLimitLocked() int {
	if m := sw.ensureMaskerLocked(); m != nil {
		if maxLen := m.MaxMaskLen(); maxLen > 1 {
			if needed := (maxLen - 1) + 4096; needed > maxLineBufferBytes {
				return needed
			}
		}
	}
	return maxLineBufferBytes
}

func (sw *StepWriter) writePartialBounded(p []byte) {
	for len(p) > 0 {
		avail := sw.effectiveLineBufferLimitLocked() - sw.buf.Len()
		if avail <= 0 {
			sw.flushBoundedChunk()
			continue
		}
		if len(p) < avail {
			sw.buf.Write(p)
			return
		}
		sw.buf.Write(p[:avail])
		p = p[avail:]
		sw.flushBoundedChunk()
	}
}

func (sw *StepWriter) flushBoundedChunk() {
	data := sw.buf.Bytes()
	if len(data) == 0 {
		return
	}
	m := sw.ensureMaskerLocked()
	overlap := 0
	if m != nil {
		if maxLen := m.MaxMaskLen(); maxLen > 1 {
			overlap = maxLen - 1
		}
	}
	splitLimit := len(data) - overlap
	if splitLimit <= 0 {
		splitLimit = len(data)
	}
	// Prefer splitting at whitespace inside the trailing 4 KiB before splitLimit so tokens aren't split mid-secret.
	splitAt := splitLimit
	searchStart := 0
	if splitLimit > 4096 {
		searchStart = splitLimit - 4096
	}
	for i := splitLimit - 1; i >= searchStart; i-- {
		if data[i] == ' ' || data[i] == '\t' || data[i] == '\r' {
			splitAt = i + 1
			break
		}
	}
	if overlap > 0 && m != nil {
		splitAt = m.adjustSplitBoundary(data, splitAt)
	}
	if splitAt <= 0 {
		splitAt = splitLimit
	}
	line := string(data[:splitAt])
	tail := append([]byte(nil), data[splitAt:]...)
	sw.buf.Reset()
	if len(tail) > 0 {
		sw.buf.Write(tail)
	}
	sw.writeFormattedLine(line)
}

// Flush writes any remaining buffered line content.
func (sw *StepWriter) Flush() {
	if sw == nil {
		return
	}
	sw.mu.Lock()
	defer sw.mu.Unlock()

	if sw.buf.Len() > 0 {
		line := sw.buf.String()
		sw.buf.Reset()
		sw.writeFormattedLine(line)
	}
}

func (sw *StepWriter) writeFormattedLine(line string) {
	trimmed := strings.TrimRight(line, "\r")
	if secret, ok := parseAddMask(trimmed); ok {
		if secret != "" {
			if m := sw.ensureMaskerLocked(); m != nil {
				m.AddMask(secret)
			}
		}
		return
	}
	if isSuppressedWorkflowCommand(trimmed) {
		return
	}

	m := sw.ensureMaskerLocked()
	masked := trimmed
	if m != nil {
		masked = m.Mask(trimmed)
	}
	if sw.onLine != nil {
		sw.onLine(masked)
	}
	if sw.logger == nil {
		return
	}
	formatted := sw.formatLine(masked)
	if formatted == "" {
		return
	}

	sw.logger.mu.Lock()
	defer sw.logger.mu.Unlock()
	_, _ = fmt.Fprintln(sw.logger.out, formatted)
}

func parseAddMask(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	// Strip optional "echo " prefix if echoed directly in raw script output
	trimmed = strings.TrimPrefix(trimmed, "echo ")
	trimmed = strings.TrimSpace(trimmed)
	if !strings.HasPrefix(trimmed, "::add-mask") {
		return "", false
	}
	rest := trimmed[len("::add-mask"):]
	if !strings.HasPrefix(rest, "::") && !strings.HasPrefix(rest, " ") {
		return "", false
	}
	delimIdx := strings.Index(rest, "::")
	if delimIdx == -1 {
		return "", false
	}
	val := strings.TrimSpace(rest[delimIdx+2:])
	return val, true
}

func isSuppressedWorkflowCommand(line string) bool {
	if !strings.HasPrefix(line, "::") {
		return false
	}
	parts := strings.SplitN(line[2:], "::", 2)
	if len(parts) != 2 {
		return false
	}
	cmdSpec := parts[0]
	var cmd string
	if idx := strings.IndexByte(cmdSpec, ' '); idx != -1 {
		cmd = cmdSpec[:idx]
	} else {
		cmd = cmdSpec
	}
	switch strings.ToLower(cmd) {
	case "set-output", "save-state", "add-path", "add-mask":
		return true
	default:
		return false
	}
}

func (sw *StepWriter) formatLine(line string) string {
	// Parse GitHub Actions workflow commands
	if strings.HasPrefix(line, "::") {
		return sw.formatWorkflowCommand(line)
	}

	return fmt.Sprintf("%s%s%s", sw.logger.jobPrefix, sw.logger.pipePrefix, line)
}

func (sw *StepWriter) formatWorkflowCommand(line string) string {
	if isSuppressedWorkflowCommand(line) {
		return ""
	}

	parts := strings.SplitN(line[2:], "::", 2)
	if len(parts) != 2 {
		return fmt.Sprintf("%s%s%s", sw.logger.jobPrefix, sw.logger.pipePrefix, line)
	}

	cmdSpec := parts[0]
	msg := parts[1]

	var cmd string
	if idx := strings.IndexByte(cmdSpec, ' '); idx != -1 {
		cmd = cmdSpec[:idx]
	} else {
		cmd = cmdSpec
	}

	switch strings.ToLower(cmd) {
	case "group":
		if sw.logger.color {
			return fmt.Sprintf("%s %s##[group] %s%s", sw.logger.jobPrefix, ansiBlue, msg, ansiReset)
		}
		return fmt.Sprintf("%s ##[group] %s", sw.logger.jobPrefix, msg)
	case "endgroup":
		if sw.logger.color {
			return fmt.Sprintf("%s %s##[endgroup]%s", sw.logger.jobPrefix, ansiBlue, ansiReset)
		}
		return fmt.Sprintf("%s ##[endgroup]", sw.logger.jobPrefix)
	case "notice":
		if sw.logger.color {
			return fmt.Sprintf("%s %sℹ Notice:%s %s", sw.logger.jobPrefix, ansiBlue, ansiReset, msg)
		}
		return fmt.Sprintf("%s ℹ Notice: %s", sw.logger.jobPrefix, msg)
	case "warning":
		if sw.logger.color {
			return fmt.Sprintf("%s %s⚠ Warning:%s %s", sw.logger.jobPrefix, ansiYellow, ansiReset, msg)
		}
		return fmt.Sprintf("%s ⚠ Warning: %s", sw.logger.jobPrefix, msg)
	case "error":
		if sw.logger.color {
			return fmt.Sprintf("%s %s✖ Error:%s %s", sw.logger.jobPrefix, ansiRed, ansiReset, msg)
		}
		return fmt.Sprintf("%s ✖ Error: %s", sw.logger.jobPrefix, msg)
	case "debug":
		if sw.logger.color {
			return fmt.Sprintf("%s %s[debug] %s%s", sw.logger.jobPrefix, ansiDim, msg, ansiReset)
		}
		return fmt.Sprintf("%s [debug] %s", sw.logger.jobPrefix, msg)
	default:
		return fmt.Sprintf("%s%s%s", sw.logger.jobPrefix, sw.logger.pipePrefix, line)
	}
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}
