import { Component, type ReactNode } from "react";
import { bi } from "../prefs";

// Never pass the fallback through the parser that just failed.
export class ReplyBoundary extends Component<{ text?: string; children: ReactNode }> {
  state = { failed: false };
  static getDerivedStateFromError() { return { failed: true }; }

  render() {
    if (!this.state.failed) return this.props.children;
    return <div className="notice warn">
      <span role="alert">{this.props.text === undefined ? bi("此区域显示失败", "Unable to display this section") : bi("无法显示这条回复的排版，已保留原文。", "Formatting failed. The original reply is available.")}</span>
      {" "}<button className="link" onClick={() => this.setState({ failed: false })}>
        {bi("重新显示", "Render again")}
      </button>
      {this.props.text && <div className="failure-detail sel">{this.props.text}</div>}
    </div>;
  }
}
