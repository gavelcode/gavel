package ui

import (
	"fmt"
	"time"
)

const (
	BranchMiddle = "├─"
	BranchLast   = "└─"
)

func Header(command string) string {
	title := Title.Render(fmt.Sprintf("\u2696  GAVEL  ///  %s", command))
	return "\n" + title + "\n"
}

func PhaseHeader(number, total int, name, description string) string {
	phase := Phase.Render(fmt.Sprintf("\u2696 PHASE %d/%d", number, total))
	label := Title.Render(name)
	desc := Dim.Render(" \u2014 " + description)
	return "\n" + phase + "  " + label + desc + "\n"
}

func PhaseItem(name, status string, ok bool) string {
	statusStyle := Success
	if !ok {
		statusStyle = Error
	}
	return fmt.Sprintf("  ├─ %s  ▌ %s\n", Dim.Render(name), statusStyle.Render(status))
}

func TreeItem(text string) string {
	return fmt.Sprintf("  ├─ %s\n", Dim.Render(text))
}

func TreeLastItem(text string) string {
	return fmt.Sprintf("  └─ %s\n", Dim.Render(text))
}

func TreeLastItemWithStatus(text, status string, ok bool) string {
	statusStyle := Success
	if !ok {
		statusStyle = Error
	}
	return fmt.Sprintf("  └─ %s — %s\n", Dim.Render(text), statusStyle.Render(status))
}

func Verdict(configPath string) string {
	return "\n" + Title.Render("\u2696  SO ORDERED") + Dim.Render(" \u2014 "+configPath) + "\n"
}

func Elapsed(dur time.Duration) string {
	dur = dur.Round(time.Second)
	hrs := int(dur.Hours())
	mins := int(dur.Minutes()) % secondsPerMinute
	secs := int(dur.Seconds()) % secondsPerMinute
	if hrs > 0 {
		return fmt.Sprintf("%dh %dm %ds", hrs, mins, secs)
	}
	if mins > 0 {
		return fmt.Sprintf("%dm %ds", mins, secs)
	}
	return fmt.Sprintf("%ds", secs)
}

func PhaseHeaderWithElapsed(number, total int, name, description, elapsed string) string {
	phase := Phase.Render(fmt.Sprintf("⚖ PHASE %d/%d", number, total))
	label := Title.Render(name)
	desc := Dim.Render(" — " + description)
	time := Dim.Render(" — " + elapsed)
	return "\n" + phase + "  " + label + desc + time + "\n"
}

func Branch(last bool) string {
	if last {
		return BranchLast
	}
	return BranchMiddle
}

func RepairAdvice(command string) string {
	return Dim.Render("   To install the Bazel files again, run "+command+".") + "\n"
}

func ExistingConfig(existing, writtenByForce string) string {
	advice := "   Use --force to overwrite " + writtenByForce + "."
	if existing != writtenByForce {
		advice = "   --force writes " + writtenByForce + ", not " + existing + ": add --config=" + existing + " to overwrite that one."
	}
	return "\n" + Dim.Render("\u2696  Config already exists:") + " " + Label.Render(existing) + "\n" +
		Dim.Render(advice) + "\n"
}
