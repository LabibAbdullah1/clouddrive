import { Component, type ErrorInfo, type ReactNode } from 'react';

interface State {
  hasError: boolean;
  message: string;
}

export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { hasError: false, message: '' };

  static getDerivedStateFromError(error: Error): State {
    return {
      hasError: true,
      message: error?.message || 'Terjadi kesalahan tampilan yang tidak terduga.',
    };
  }

  componentDidCatch(_error: Error, _info: ErrorInfo) {
    // Error is already captured in state for user-visible recovery UI.
  }

  render() {
    if (!this.state.hasError) {
      return this.props.children;
    }
    return (
      <div className="flex min-h-dvh items-center justify-center bg-[var(--bg)] p-5 text-[var(--text)]">
        <main className="surface-card w-full max-w-[420px] p-6 text-center sm:p-7">
          <div className="mb-3 inline-block rounded-[var(--radius-sm)] bg-[var(--danger-soft)] px-2.5 py-1 font-mono text-xs font-semibold text-[var(--danger)]">
            Terjadi Kesalahan
          </div>
          <h1 className="m-0 text-xl font-semibold tracking-tight">Halaman gagal dimuat</h1>
          <p className="mt-2 mb-5 text-sm text-[var(--text-muted)]">{this.state.message}</p>
          <div className="flex flex-col gap-2 sm:flex-row sm:justify-center">
            <button
              type="button"
              className="btn btn-primary min-h-[44px]"
              onClick={() => window.location.reload()}
            >
              Muat ulang
            </button>
            <a href="/" className="btn min-h-[44px]">
              Kembali ke beranda
            </a>
          </div>
        </main>
      </div>
    );
  }
}
