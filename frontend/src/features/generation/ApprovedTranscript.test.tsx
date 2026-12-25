import {it,expect} from "vitest";
import {render,screen} from "@testing-library/react";
import type { JobStatusResponse } from "@/features/images/api";
import { ApprovedTranscript, copyForAsset } from "./ApprovedTranscript";

it("uses only the completed job for the exact image and version",()=>{
 const copy={contentVersion:2,title:"Kỹ thuật",sections:[{heading:"Nhóm",textLabels:["Kiểm thử"]}]};
 const job={approvedCopy:copy,resultAssetId:"a",versionId:"v2",status:"succeeded"} as JobStatusResponse;
 expect(copyForAsset(job,"a","v2")).toEqual(copy);
 expect(copyForAsset(job,"a","v1")).toBeUndefined();
 expect(copyForAsset(job,"b")).toBeUndefined();
 expect(copyForAsset({...job,status:"failed"},"a")).toBeUndefined();
 render(<ApprovedTranscript copy={copy} vi />);
 expect(screen.getByTestId("approved-copy").textContent).toContain("Kiểm thử");
});
