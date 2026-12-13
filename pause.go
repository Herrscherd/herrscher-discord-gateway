package discord

func (m messages) pauseText(reason string) string {
	switch reason {
	case "cost":
		return m.say("discord.pause.cost", nil)
	case "tokens":
		return m.say("discord.pause.tokens", nil)
	case "cohort_cost":
		return m.say("discord.pause.cohort_cost", nil)
	case "cohort_tokens":
		return m.say("discord.pause.cohort_tokens", nil)
	}
	return m.say("discord.pause.unknown", nil)
}
