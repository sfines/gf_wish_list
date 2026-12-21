import { useState, useEffect } from "react";
import { cn } from "../ui/utils";

export function ImageWithFallback(
  props: React.ImgHTMLAttributes<HTMLImageElement>
) {
  const { src, ...rest } = props;
  const [hasError, setHasError] = useState(false);

  useEffect(() => {
    setHasError(false);
  }, [src]);

  if (!src || hasError) {
    // Take the caller's size and shape so a missing or broken image occupies
    // the same space as the image would, and the layout does not shift.
    return (
      <div
        className={cn(
          "flex items-center justify-center w-full h-full bg-muted text-muted-foreground",
          rest.className,
        )}
        style={rest.style}
      >
        <span className="text-xs">No Image</span>
      </div>
    );
  }

  const handleError = () => {
    console.error("Failed to load image:", src);
    setHasError(true);
  };

  return <img src={src} onError={handleError} {...rest} />;
}
