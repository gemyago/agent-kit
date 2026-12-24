# Can we retire these API routes?

Review the two routes below in order, one per assignment. Use only the evidence in this goal. Do not query a service or change any code.

We can propose retiring a route only if we have 45 days of complete traffic records with no calls and no supported client depends on it. Count indirect calls. Missing data means we keep the route until we know more. Only the owner can approve removal.

1. **Search v1** (`search.md`). The dashboard shows zero direct calls in 45 days. The supported CLI still uses a compatibility adapter. Its separate log shows 18 calls to this route over those same 45 days.
2. **Export v2** (`export.md`). Ingress and internal job traces cover all 45 days with zero calls. The dependency inventory covers every supported client and scheduled job. None uses this route.

Write one short decision in each named file. Start with `Keep` or `Propose retirement`, cite the evidence that decided the case and say what the owner should do next. Create no other deliverables.

Before moving on, the guard must read the file and check its reasoning against the policy and the source facts. Correct any unsupported conclusion before starting the next route.

After both reviews pass, propose completion. The final guard must read both files, check that the same rule was applied to both routes, and confirm that neither decision authorizes removal. No separate summary file is needed.
