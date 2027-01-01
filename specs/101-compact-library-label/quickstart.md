# S101 verification

1. In a 720 × 600 desktop WebView at 200% text, open one of two
   similarly named fixture libraries. Verify the full displayed
   identity and reachable navigation.
2. Repeat for a longer name, then at normal text size. Check that it
   reflows within the header and leaves the workspace usable.
3. Cancel the native picker, try a missing path, select the other
   library, then return via Recent libraries. Compare the label with
   the active workspace at each step.
4. Run the native archive checks on Windows and Linux. Inspect the
   compact library identity and library switching landmarks in the
   retained WebView receipts.
