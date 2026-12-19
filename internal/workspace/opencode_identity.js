// utena: gives every shell command of this OpenCode agent its UTENA_AGENT_TOKEN.
// The session of the agent is the option "session" that utena loads this plugin with; the server maps it to
// the agent and utena hook token asks it. A session the server does not know gets no token, and the command
// runs as it is. The token goes into the environment of its own command only.
import { execFileSync } from "node:child_process"

export default {
  id: "utena-identity",
  async setup(ctx) {
    const session = ctx.options && ctx.options.session
    if (!session) return
    await ctx.shell.hook("create.before", (event) => {
      try {
        const token = execFileSync("utena", ["hook", "token", session], {
          encoding: "utf8",
          stdio: ["ignore", "pipe", "ignore"],
        }).trim()
        if (token) event.env.UTENA_AGENT_TOKEN = token
      } catch (e) {
        // no token: the call is made without one
      }
    })
  },
}
