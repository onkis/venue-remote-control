> **Superseded 2026-12-09.** The project goal is now the HTML mixer: see `docs/specs/README.md` and `docs/mixer-design.md`. The text below is the original brief.

# Project

I have an Avid Venue Profile Mix Rack System 48x32 at my church
I'd like to be able to remote control it. I would like to automate things like: patching, showfile load, preset load and preset save. 

ECx Ethernet Control seem slike the best option. What approach should we take? I'd love to take a walk, crawal run appraoch.
At its end state this system would connect to PCO (planning center online) look at the upcoming sunday plan and automatically
configure the console based on the people who are playing that week. Each player (drummer, bass, accoustic, electric, keys, vocals, synth)
would have presets saved and loaded. Presets would include what stage patch, eq, compresion, hpf, gain, gate and plugin settings. 
Each week a "baseline" setting would be loaded then based on who was playing that week additional settings would be loaded
at the end of each sunday if the mix sounded really good for a particular player or vocalist there should be an ability to "save as new preset" for 
a specific player/vocalist.
This system should also have a CLI and MCP interface to handle changes from an agent for things like
Interview me to find the real goal of this project
Bias toward small compartmentalized specs.
Make me verify key decisions explicitly to ensure nothing is missed
