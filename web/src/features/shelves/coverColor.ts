import { useEffect, useState } from "react";

// White text needs 4.5:1 against its background, hence a relative luminance of at most 0.18.
const maxLuminance = 0.18;

function linear(v: number): number {
  const c = v / 255;
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
}

/** The colour itself, darkened as far as white lettering needs. */
export function readableUnderWhite(r: number, g: number, b: number): string {
  let [x, y, z] = [r, g, b];
  while (0.2126 * linear(x) + 0.7152 * linear(y) + 0.0722 * linear(z) > maxLuminance) {
    [x, y, z] = [Math.floor(x * 0.92), Math.floor(y * 0.92), Math.floor(z * 0.92)];
  }
  return `rgb(${x} ${y} ${z})`;
}

/** The average colour of a cover served by this app, or undefined while unknown. */
export function useCoverColor(src: string | undefined): string | undefined {
  const [color, setColor] = useState<string>();
  useEffect(() => {
    if (!src) return;
    let stale = false;
    const image = new Image();
    image.onload = () => {
      const canvas = document.createElement("canvas");
      canvas.width = canvas.height = 1;
      const context = canvas.getContext("2d");
      if (!context || stale) return;
      context.drawImage(image, 0, 0, 1, 1);
      const [r = 0, g = 0, b = 0] = context.getImageData(0, 0, 1, 1).data;
      setColor(readableUnderWhite(r, g, b));
    };
    image.src = src;
    return () => {
      stale = true;
    };
  }, [src]);
  return color;
}
