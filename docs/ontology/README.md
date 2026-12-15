# OWL Export

`kubernetes-ontology.owl` is a static RDF/XML OWL schema generated from the
current in-memory graph model:

```bash
make owl
```

The export covers:
- `model.NodeKind` as OWL classes
- `model.RelationSpec` / `model.EdgeKind` as OWL object properties, including
  domain/range, inverse relation, cardinality, default provenance, and resolver hints
- core node attributes and edge provenance as datatype properties
- resolver/source/state annotations shared by the resolver edge constructors
  and OWL export

This is a schema-level export, not a live cluster fact dump. Runtime graph
instances can be materialized later by mapping each node `canonicalId` to an OWL
individual and each edge to either an object property assertion or a reified
`RelationAssertion` when provenance must be preserved.

## Cardinality in a single snapshot

The generator reads the following constraints from `model.RelationSpec`.

| Property | OWL characteristics | Effect |
| --- | --- | --- |
| `managed_by` | Functional | A Pod has at most one direct controller. A controller may own many Pods through the inverse `owns_pod`. |
| `bound_to_pv` | Functional and inverse-functional | A PVC binds to at most one PV and a PV binds to at most one PVC. |

Neither property requires a link. Keep snapshots separate when testing changes
over time. Scheduling, Service selection and Deployment ancestry are independent
of the direct controller limit.

OWL does not assume different names denote different individuals. When testing
two conflicting targets or sources in Protégé, declare the pair different
(`DifferentIndividuals` or `owl:differentFrom`). Otherwise a reasoner can infer
that both names denote the same individual. These axioms apply to direct object
property assertions. The collector still checks UIDs, controller flags, binding
phases and reciprocal references before emitting edges.
