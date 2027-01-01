# S102 research

The real barrier regression passed with Windows base CPython 3.12.9 and
failed with `File barrier event identity differs` from a clean venv of the
same interpreter. The venv launches a redirector, while the actual worker
emits the armed event.

The barrier script and its local imports use only the standard library.
On Windows select the base executable reported by CPython, including in
base mode where it is the same interpreter. Use the existing interpreter
when the base executable is unavailable. The PID comparison still rejects
a launch that reports a different process.

Checking Windows Job Object membership would change the identity rule to
admit descendants and require additional handle validation. The direct
launch preserves the narrower process contract. Linux keeps its current
interpreter and file-lease behavior.
