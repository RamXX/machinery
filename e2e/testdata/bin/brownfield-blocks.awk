# Extract the shell blocks for a brownfield guide example, in document order.
# The walkthrough uses every subsection outside the separate fixture examples.
BEGIN { section = "walkthrough" }
/^```/ {
    if (fenced) {
        fenced = 0
    } else {
        fenced = 1
        shell = ($0 == "```sh")
    }
    next
}
fenced {
    if (shell && section == example) print
    next
}
/^## / { section = "walkthrough" }
/^### / {
    section = "walkthrough"
    if ($0 == "### Put the configuration in the project before you adopt") section = "config"
    if ($0 == "### Unit tests your project keeps") section = "unit"
    if ($0 == "### Your tests are not in Go") section = "shell"
}
