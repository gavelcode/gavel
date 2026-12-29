package initgavel

import "github.com/usegavel/gavel/core/platform/userinterface/cli/ui"

func repairAdvice(command string) string {
	return ui.Dim.Render("   To install the Bazel files again, run "+command+".") + "\n"
}

func existingConfig(existing, writtenByForce string) string {
	advice := "   Use --force to overwrite " + writtenByForce + "."
	if existing != writtenByForce {
		advice = "   --force writes " + writtenByForce + ", not " + existing + ": add --config=" + existing + " to overwrite that one."
	}
	return "\n" + ui.Dim.Render("\u2696  Config already exists:") + " " + ui.Label.Render(existing) + "\n" +
		ui.Dim.Render(advice) + "\n"
}
