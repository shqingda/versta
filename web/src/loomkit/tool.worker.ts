import { execute } from "./execute";

self.onmessage = ({ data }: MessageEvent<string>) => self.postMessage(execute(data));
