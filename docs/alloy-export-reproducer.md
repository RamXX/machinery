# Draft for the Alloy CLI maintainers

Alloy v6.2.0, org.alloytools.alloy.dist.jar, SHA-256
`6b8c1cb5bc93bedfc7c61435c4e1ab6e688a242dc702a394628d9a9801edb78d`.

Save as mini.als.

```alloy
one sig Item {}
sig Record { state: one Item }
one sig Root { ref: one Record }
fact { one Record }
assert Empty { no Root.ref }
check Empty for 4
```

```sh
java -jar org.alloytools.alloy.dist.jar exec -q -o xml -t xml mini.als
java -jar org.alloytools.alloy.dist.jar exec -q -o json -t json mini.als
```

Expected each JSON projection to contain a single Record with one state
and a reference to that same Record. In the XML invocation,
Empty-solution-0.xml contains Root$0 → Record$0 → Item$0.
In the same invocation, receipt.json contains these user atoms.

```json
{"Item$0":{},"Record$3":{"state":[]},"Root$0":{"ref":[["Record$0"]]}}
```

The JSON invocation also emits a dangling reference and empty state.
At scope 1 both projections are consistent.
