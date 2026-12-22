import { SegmentLoader } from "@/components/ui/segment-loader";

export default function Loading() {
  return (
    <div
      style={{
        minHeight: "calc(100dvh - 80px)",
        display: "grid",
        placeItems: "center",
      }}
    >
      <SegmentLoader size="md" label="Loading page" />
    </div>
  );
}
